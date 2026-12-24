// Package ratelimit implements an in-memory token bucket rate limiter and
// HTTP middleware. It is independent of authentication: callers supply a
// KeyFunc that identifies the bucket, normally the client IP address (see
// ClientIP). State lives in process memory and resets when the server restarts.
package ratelimit

import (
	"math"
	"sync"
	"time"
)

// Clock returns the current time. Injecting a clock makes the limiter
// deterministic in tests.
type Clock func() time.Time

// Option configures a Limiter.
type Option func(*Limiter)

// WithClock replaces the limiter's time source. It is intended for tests.
// Passing a nil clock leaves the default unchanged.
func WithClock(clock Clock) Option {
	return func(l *Limiter) {
		if clock != nil {
			l.now = clock
		}
	}
}

// Decision is the outcome of a single Allow call.
type Decision struct {
	// Allowed reports whether the request may proceed.
	Allowed bool
	// Limit is the bucket capacity (the configured request limit).
	Limit int
	// Remaining is the number of whole tokens left after this request. It is
	// zero when the request is denied.
	Remaining int
	// RetryAfter is, on denial, how long until one full token is available.
	RetryAfter time.Duration
}

// RetryAfterSeconds returns the Retry-After header value: whole seconds,
// rounded up and clamped to at least 1.
func (d Decision) RetryAfterSeconds() int {
	seconds := int(math.Ceil(d.RetryAfter.Seconds()))
	if seconds < 1 {
		return 1
	}
	return seconds
}

// fallbackKey is the bucket shared by requests with an empty key. It contains
// a NUL byte, which cannot appear in a client address or HTTP header value, so
// it cannot collide with a real key.
const fallbackKey = "\x00anonymous"

// epsilon absorbs floating-point drift when comparing token counts, so an
// exact refill boundary counts as a full token.
const epsilon = 1e-9

// maxCleanupInterval caps how often idle buckets are swept: intervals shorter
// than a minute are swept at most once per interval, longer ones once a minute.
const maxCleanupInterval = time.Minute

// Limiter is a concurrency-safe, per-key token bucket limiter.
//
// Each bucket has capacity limit and refills at limit tokens per interval,
// starting full. Refill is lazy: elapsed time is accounted for only when Allow
// is called. A bucket that has been idle for at least one full interval is
// indistinguishable from a fresh bucket, so Allow periodically sweeps idle
// buckets out of the map to keep memory bounded when clients come and go.
type Limiter struct {
	mu           sync.Mutex
	limit        int
	interval     time.Duration
	cleanupEvery time.Duration
	now          Clock
	buckets      map[string]*bucket
	lastCleanup  time.Time
	cleanupReady bool
}

// bucket is the token state for a single key.
type bucket struct {
	tokens float64
	last   time.Time
}

// New returns a Limiter that allows bursts of up to limit requests and refills
// at limit tokens per interval. For example, New(60, time.Minute) allows 60
// requests per minute with a burst of 60, refilling one token per second.
//
// New panics when limit is less than 1 or interval is not positive. Config
// validation rejects those values before they reach New, so reaching it with
// them indicates a programming error.
func New(limit int, interval time.Duration, opts ...Option) *Limiter {
	if limit < 1 {
		panic("ratelimit: limit must be at least 1")
	}
	if interval <= 0 {
		panic("ratelimit: interval must be greater than 0")
	}

	cleanupEvery := interval
	if cleanupEvery > maxCleanupInterval {
		cleanupEvery = maxCleanupInterval
	}

	l := &Limiter{
		limit:        limit,
		interval:     interval,
		cleanupEvery: cleanupEvery,
		now:          time.Now,
		buckets:      make(map[string]*bucket),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(l)
		}
	}
	return l
}

// Allow consumes one token for key if one is available and reports the
// resulting quota state. An empty key uses a shared fallback bucket.
//
// Allow is safe for concurrent use. It reads the clock once and uses that
// instant for cleanup, refill, and bucket timestamps so a single call observes
// a consistent time. Refill is lazy: elapsed time is only accounted for when
// Allow is called.
func (l *Limiter) Allow(key string) Decision {
	if key == "" {
		key = fallbackKey
	}
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	// Opportunistic cleanup. lastCleanup is initialized on the first call
	// rather than in New so an injected clock set through WithClock is always
	// honored, even when it starts at the zero time.
	if !l.cleanupReady {
		l.cleanupReady = true
		l.lastCleanup = now
	} else if now.Sub(l.lastCleanup) >= l.cleanupEvery {
		l.sweepLocked(now)
		l.lastCleanup = now
	}

	b := l.buckets[key]
	if b == nil {
		b = &bucket{tokens: float64(l.limit), last: now}
		l.buckets[key] = b
	} else if elapsed := now.Sub(b.last); elapsed > 0 {
		refilled := float64(l.limit) * float64(elapsed) / float64(l.interval)
		b.tokens = math.Min(float64(l.limit), b.tokens+refilled)
		b.last = now
	}

	if b.tokens+epsilon >= 1 {
		b.tokens -= 1
		if b.tokens < 0 {
			b.tokens = 0
		}
		return Decision{
			Allowed:   true,
			Limit:     l.limit,
			Remaining: int(math.Floor(b.tokens + epsilon)),
		}
	}

	// Not enough tokens: report how long until one full token is available.
	// At limit tokens per interval, one token takes interval/limit.
	//
	// Clamp before converting to time.Duration: converting a float64 at or
	// above 2^63 to int64 is implementation-dependent (it saturates on arm64
	// but can wrap negative on amd64). A configuration with limit 1 and an
	// interval near the maximum time.Duration can reach that range. Also clamp
	// the low end to one nanosecond so a denial always carries a positive
	// delay; RetryAfterSeconds rounds it up to whole seconds (minimum 1).
	need := 1 - b.tokens
	waitNanos := need * float64(l.interval) / float64(l.limit)
	var wait time.Duration
	if waitNanos >= float64(math.MaxInt64) {
		wait = time.Duration(math.MaxInt64)
	} else {
		wait = time.Duration(waitNanos)
	}
	if wait < time.Nanosecond {
		wait = time.Nanosecond
	}
	return Decision{
		Allowed:    false,
		Limit:      l.limit,
		Remaining:  0,
		RetryAfter: wait,
	}
}

// sweepLocked deletes buckets that have been idle for at least one full refill
// interval. Such a bucket would refill to capacity before its next use, so
// dropping it is indistinguishable from keeping it. The caller must hold l.mu.
func (l *Limiter) sweepLocked(now time.Time) {
	for key, b := range l.buckets {
		if now.Sub(b.last) >= l.interval {
			delete(l.buckets, key)
		}
	}
}

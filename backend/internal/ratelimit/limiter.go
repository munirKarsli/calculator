// Package ratelimit implements an in-memory token bucket rate limiter and
// HTTP middleware. It is independent of authentication: callers pass a KeyFunc
// that identifies the bucket, typically from the authenticated API key.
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
	// Limit is the bucket capacity (the configured burst).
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
// a NUL byte, which cannot appear in an HTTP header value, so it cannot
// collide with a real API key.
const fallbackKey = "\x00anonymous"

// epsilon absorbs floating-point drift when comparing token counts, so an
// exact refill boundary counts as a full token.
const epsilon = 1e-9

// Limiter is a concurrency-safe, per-key token bucket limiter. Each bucket
// starts full, refills lazily at a fixed rate, and never exceeds the burst
// capacity.
type Limiter struct {
	mu      sync.Mutex
	rps     float64
	burst   int
	now     Clock
	buckets map[string]*bucket
}

// bucket is the token state for a single key.
type bucket struct {
	tokens float64
	last   time.Time
}

// New returns a Limiter that refills at rps tokens per second and allows
// bursts of up to burst requests. It panics when rps is not a finite positive
// number or burst is less than 1: configuration validation rejects those
// values, so reaching New with them indicates a programming error.
func New(rps float64, burst int, opts ...Option) *Limiter {
	if math.IsNaN(rps) || math.IsInf(rps, 0) || rps <= 0 {
		panic("ratelimit: rps must be a finite number greater than 0")
	}
	if burst < 1 {
		panic("ratelimit: burst must be at least 1")
	}

	l := &Limiter{
		rps:     rps,
		burst:   burst,
		now:     time.Now,
		buckets: make(map[string]*bucket),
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
// Refill is lazy: elapsed time is only accounted for when Allow is called.
func (l *Limiter) Allow(key string) Decision {
	if key == "" {
		key = fallbackKey
	}
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	b := l.buckets[key]
	if b == nil {
		b = &bucket{tokens: float64(l.burst), last: now}
		l.buckets[key] = b
	} else if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens = math.Min(float64(l.burst), b.tokens+elapsed*l.rps)
		b.last = now
	}

	if b.tokens+epsilon >= 1 {
		b.tokens -= 1
		if b.tokens < 0 {
			b.tokens = 0
		}
		return Decision{
			Allowed:   true,
			Limit:     l.burst,
			Remaining: int(math.Floor(b.tokens + epsilon)),
		}
	}

	// Not enough tokens: report how long until one full token is available.
	wait := time.Duration((1 - b.tokens) / l.rps * float64(time.Second))
	if wait < 0 {
		wait = 0
	}
	return Decision{
		Allowed:    false,
		Limit:      l.burst,
		Remaining:  0,
		RetryAfter: wait,
	}
}

package ratelimit

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeClock is a manually advanced, concurrency-safe clock for deterministic
// rate limit tests.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Unix(1_700_000_000, 0)}
}

// newZeroFakeClock starts at the zero time.Time value, which is a useful edge
// case for lazy initialization.
func newZeroFakeClock() *fakeClock {
	return &fakeClock{}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newTestLimiter(clock *fakeClock, limit int, interval time.Duration) *Limiter {
	return New(limit, interval, WithClock(clock.Now))
}

// bucketKeys returns a snapshot of the limiter's current bucket keys. It takes
// the limiter mutex so it is safe to call after concurrent tests too.
func bucketKeys(l *Limiter) map[string]bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	keys := make(map[string]bool, len(l.buckets))
	for key := range l.buckets {
		keys[key] = true
	}
	return keys
}

// bucketCount returns the current number of tracked buckets.
func bucketCount(l *Limiter) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}

func TestAllowBurstThenDeny(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 3, 3*time.Second) // 1 token per second

	for i, wantRemaining := range []int{2, 1, 0} {
		d := l.Allow("client")
		if !d.Allowed {
			t.Fatalf("request %d: Allowed = false, want true", i+1)
		}
		if d.Limit != 3 {
			t.Errorf("request %d: Limit = %d, want 3", i+1, d.Limit)
		}
		if d.Remaining != wantRemaining {
			t.Errorf("request %d: Remaining = %d, want %d", i+1, d.Remaining, wantRemaining)
		}
		if d.RetryAfter != 0 {
			t.Errorf("request %d: RetryAfter = %v, want 0 on allow", i+1, d.RetryAfter)
		}
	}

	d := l.Allow("client")
	if d.Allowed {
		t.Fatal("fourth request: Allowed = true, want false")
	}
	if d.Limit != 3 || d.Remaining != 0 {
		t.Errorf("denied decision = {Limit: %d, Remaining: %d}, want {3, 0}", d.Limit, d.Remaining)
	}
	// One token at 3 tokens per 3 seconds takes 1 second.
	if d.RetryAfter != time.Second {
		t.Errorf("RetryAfter = %v, want %v", d.RetryAfter, time.Second)
	}
}

func TestAllowDefaultLimitRefill(t *testing.T) {
	// The production default: 60 requests per minute, i.e. one token per second.
	clock := newFakeClock()
	l := newTestLimiter(clock, 60, time.Minute)

	for i := 0; i < 60; i++ {
		d := l.Allow("client")
		if !d.Allowed {
			t.Fatalf("request %d: Allowed = false, want true", i+1)
		}
		if d.Limit != 60 {
			t.Errorf("request %d: Limit = %d, want 60", i+1, d.Limit)
		}
		if want := 59 - i; d.Remaining != want {
			t.Errorf("request %d: Remaining = %d, want %d", i+1, d.Remaining, want)
		}
	}

	d := l.Allow("client")
	if d.Allowed {
		t.Fatal("61st request: Allowed = true, want false")
	}
	if d.Limit != 60 || d.Remaining != 0 {
		t.Errorf("denied decision = {Limit: %d, Remaining: %d}, want {60, 0}", d.Limit, d.Remaining)
	}
	if d.RetryAfter != time.Second {
		t.Errorf("RetryAfter = %v, want %v", d.RetryAfter, time.Second)
	}

	// Half a second refills half a token: still denied, half the wait remains.
	clock.Advance(500 * time.Millisecond)
	d = l.Allow("client")
	if d.Allowed {
		t.Fatal("after 500ms: Allowed = true, want false")
	}
	if d.RetryAfter != 500*time.Millisecond {
		t.Errorf("after 500ms: RetryAfter = %v, want %v", d.RetryAfter, 500*time.Millisecond)
	}

	// Another half second completes the token; consuming it leaves none.
	clock.Advance(500 * time.Millisecond)
	d = l.Allow("client")
	if !d.Allowed || d.Remaining != 0 {
		t.Fatalf("after 1s: Allowed = %v, Remaining = %d, want true, 0", d.Allowed, d.Remaining)
	}
}

func TestAllowRefill(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 2, time.Second) // burst 2, one token every 500ms

	if !l.Allow("key").Allowed || !l.Allow("key").Allowed {
		t.Fatal("initial burst of 2 should be allowed")
	}

	// Empty bucket: one token at 2/sec takes 500ms.
	if d := l.Allow("key"); d.Allowed || d.RetryAfter != 500*time.Millisecond {
		t.Fatalf("after burst: Allowed = %v, RetryAfter = %v, want false, 500ms", d.Allowed, d.RetryAfter)
	}

	// 250ms refills half a token: still denied, half the wait remains.
	clock.Advance(250 * time.Millisecond)
	if d := l.Allow("key"); d.Allowed || d.RetryAfter != 250*time.Millisecond {
		t.Fatalf("after 250ms: Allowed = %v, RetryAfter = %v, want false, 250ms", d.Allowed, d.RetryAfter)
	}

	// Another 250ms completes the token; consuming it leaves zero remaining.
	clock.Advance(250 * time.Millisecond)
	if d := l.Allow("key"); !d.Allowed || d.Remaining != 0 {
		t.Fatalf("after 500ms: Allowed = %v, Remaining = %d, want true, 0", d.Allowed, d.Remaining)
	}

	// Long idle periods refill only up to the capacity.
	clock.Advance(10 * time.Second)
	if d := l.Allow("key"); !d.Allowed || d.Remaining != 1 {
		t.Fatalf("burst refill first request: Allowed = %v, Remaining = %d, want true, 1", d.Allowed, d.Remaining)
	}
	if d := l.Allow("key"); !d.Allowed || d.Remaining != 0 {
		t.Fatalf("burst refill second request: Allowed = %v, Remaining = %d, want true, 0", d.Allowed, d.Remaining)
	}
	if d := l.Allow("key"); d.Allowed {
		t.Fatal("burst refill third request: Allowed = true, want false (capacity is 2)")
	}
}

func TestAllowFractionalRefill(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 4, time.Second) // burst 4, one token every 250ms

	for i := 0; i < 4; i++ {
		if !l.Allow("key").Allowed {
			t.Fatalf("initial request %d denied, want allowed", i+1)
		}
	}

	// 300ms refills 1.2 tokens: one is consumed and 0.2 remains (0 whole tokens).
	clock.Advance(300 * time.Millisecond)
	if d := l.Allow("key"); !d.Allowed || d.Remaining != 0 {
		t.Fatalf("after 300ms: Allowed = %v, Remaining = %d, want true, 0", d.Allowed, d.Remaining)
	}

	// 200ms later the leftover 0.2 plus 0.8 reaches exactly one token. This is
	// the floating-point boundary the limiter's epsilon guards against.
	clock.Advance(200 * time.Millisecond)
	if d := l.Allow("key"); !d.Allowed || d.Remaining != 0 {
		t.Fatalf("after 500ms: Allowed = %v, Remaining = %d, want true, 0", d.Allowed, d.Remaining)
	}

	// 100ms refills 0.4 tokens: still short of a token, and the remaining wait
	// is (1 - 0.4) * 1s / 4 = 150ms.
	clock.Advance(100 * time.Millisecond)
	d := l.Allow("key")
	if d.Allowed {
		t.Fatal("after 100ms: Allowed = true, want false")
	}
	if d.RetryAfter <= 0 || d.RetryAfter > 150*time.Millisecond {
		t.Errorf("after 100ms: RetryAfter = %v, want in (0, 150ms]", d.RetryAfter)
	}

	// 150ms more completes the token.
	clock.Advance(150 * time.Millisecond)
	if d := l.Allow("key"); !d.Allowed || d.Remaining != 0 {
		t.Fatalf("after 250ms: Allowed = %v, Remaining = %d, want true, 0", d.Allowed, d.Remaining)
	}
}

func TestAllowPerKeyIsolation(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 2, time.Second)

	for i := 0; i < 2; i++ {
		if !l.Allow("alpha").Allowed {
			t.Fatalf("alpha request %d denied, want allowed", i+1)
		}
	}
	if l.Allow("alpha").Allowed {
		t.Fatal("alpha third request allowed, want denied")
	}

	// beta has its own full bucket and is unaffected by alpha's exhaustion.
	for i := 0; i < 2; i++ {
		if !l.Allow("beta").Allowed {
			t.Fatalf("beta request %d denied, want allowed", i+1)
		}
	}
	if l.Allow("beta").Allowed {
		t.Fatal("beta third request allowed, want denied")
	}
	if l.Allow("alpha").Allowed {
		t.Fatal("alpha allowed while still empty, want denied")
	}

	// Refill applies to each key independently.
	clock.Advance(time.Second)
	if !l.Allow("alpha").Allowed {
		t.Fatal("alpha after refill denied, want allowed")
	}
	if !l.Allow("beta").Allowed {
		t.Fatal("beta after refill denied, want allowed")
	}
}

func TestAllowEmptyKeyUsesFallbackBucket(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 1, time.Second)

	if !l.Allow("").Allowed {
		t.Fatal("first empty-key request denied, want allowed")
	}
	if l.Allow("").Allowed {
		t.Fatal("second empty-key request allowed, want denied (shared fallback bucket)")
	}
	// The fallback bucket key is shared with direct Allow calls using it.
	if l.Allow(fallbackKey).Allowed {
		t.Fatal("fallbackKey request allowed, want denied (same shared fallback bucket)")
	}

	// Real keys do not share the fallback bucket.
	if !l.Allow("real-key").Allowed {
		t.Fatal("real-key request denied, want allowed")
	}
	if l.Allow("real-key").Allowed {
		t.Fatal("second real-key request allowed, want denied")
	}
}

func TestAllowConcurrent(t *testing.T) {
	clock := newFakeClock() // never advances, so token counts are deterministic
	l := newTestLimiter(clock, 5, time.Hour)

	const (
		keys       = 8
		perKey     = 25
		wantAllows = keys * 5
	)

	var allowed atomic.Int64
	var wg sync.WaitGroup
	for k := 0; k < keys; k++ {
		key := fmt.Sprintf("key-%d", k)
		for i := 0; i < perKey; i++ {
			wg.Add(1)
			go func(key string) {
				defer wg.Done()
				d := l.Allow(key)
				if d.Limit != 5 {
					t.Errorf("Allow(%q).Limit = %d, want 5", key, d.Limit)
				}
				if d.Remaining < 0 || d.Remaining > 4 {
					t.Errorf("Allow(%q).Remaining = %d, want in [0, 4]", key, d.Remaining)
				}
				if d.Allowed {
					allowed.Add(1)
				} else if d.RetryAfter <= 0 {
					t.Errorf("Allow(%q) denied with non-positive RetryAfter %v", key, d.RetryAfter)
				}
			}(key)
		}
	}
	wg.Wait()

	if got := allowed.Load(); got != wantAllows {
		t.Fatalf("allowed = %d, want %d (exactly the limit per key)", got, wantAllows)
	}
	for k := 0; k < keys; k++ {
		if d := l.Allow(fmt.Sprintf("key-%d", k)); d.Allowed {
			t.Errorf("key-%d allowed after its burst was exhausted", k)
		}
	}
	if got := bucketCount(l); got != keys {
		t.Errorf("bucket count = %d, want %d", got, keys)
	}
}

// TestAllowConcurrentWithCleanup exercises Allow, refill, and bucket sweeping
// from many goroutines while the injected clock advances. The race detector
// verifies the mutex protects the bucket map and each bucket's state.
func TestAllowConcurrentWithCleanup(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 3, 100*time.Millisecond)

	const (
		workers    = 12
		iterations = 40
		keyCount   = 6
	)

	stop := make(chan struct{})
	var clockWG sync.WaitGroup
	clockWG.Add(1)
	go func() {
		defer clockWG.Done()
		for {
			select {
			case <-stop:
				return
			default:
				clock.Advance(10 * time.Millisecond)
			}
		}
	}()

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < iterations; i++ {
				key := fmt.Sprintf("client-%d", (worker+i)%keyCount)
				d := l.Allow(key)
				if d.Limit != 3 {
					t.Errorf("Allow(%q).Limit = %d, want 3", key, d.Limit)
				}
				if d.Remaining < 0 || d.Remaining > 2 {
					t.Errorf("Allow(%q).Remaining = %d, want in [0, 2]", key, d.Remaining)
				}
				if !d.Allowed && d.RetryAfter <= 0 {
					t.Errorf("Allow(%q) denied with non-positive RetryAfter %v", key, d.RetryAfter)
				}
			}
		}(w)
	}
	wg.Wait()
	close(stop)
	clockWG.Wait()

	if got := bucketCount(l); got > keyCount {
		t.Errorf("bucket count = %d, want <= %d", got, keyCount)
	}
}

func TestAllowCleanup(t *testing.T) {
	t.Run("idle buckets are pruned when the sweep runs", func(t *testing.T) {
		clock := newFakeClock()
		l := newTestLimiter(clock, 2, 3*time.Second)

		l.Allow("idle-a")
		l.Allow("idle-b")

		// One full interval later a sweep is due; both buckets are exactly one
		// interval idle and are indistinguishable from new buckets.
		clock.Advance(3 * time.Second)
		d := l.Allow("fresh")
		if !d.Allowed || d.Remaining != 1 {
			t.Fatalf("fresh: Allowed = %v, Remaining = %d, want true, 1", d.Allowed, d.Remaining)
		}

		got := bucketKeys(l)
		want := map[string]bool{"fresh": true}
		if len(got) != len(want) || !got["fresh"] {
			t.Errorf("buckets after sweep = %v, want %v", got, want)
		}
	})

	t.Run("recently used bucket is kept", func(t *testing.T) {
		clock := newFakeClock()
		l := newTestLimiter(clock, 2, 3*time.Second)

		l.Allow("idle")
		l.Allow("active")

		// Refresh "active" halfway through the interval; no sweep runs yet.
		clock.Advance(1500 * time.Millisecond)
		l.Allow("active")

		// At the interval boundary the sweep prunes "idle" (3s since last use)
		// but keeps "active" (1.5s since last use).
		clock.Advance(1500 * time.Millisecond)
		l.Allow("trigger")

		got := bucketKeys(l)
		if !got["active"] {
			t.Errorf("buckets = %v, want recently used 'active' kept", got)
		}
		if got["idle"] {
			t.Errorf("buckets = %v, want idle bucket pruned", got)
		}
		if !got["trigger"] {
			t.Errorf("buckets = %v, want new 'trigger' bucket present", got)
		}
	})

	t.Run("long intervals are swept at most once per minute", func(t *testing.T) {
		clock := newFakeClock()
		l := newTestLimiter(clock, 2, 2*time.Minute)

		start := clock.Now()
		l.Allow("a")
		if !l.lastCleanup.Equal(start) {
			t.Fatalf("lastCleanup = %v after first Allow, want %v", l.lastCleanup, start)
		}

		// 30s later: no sweep yet (cleanup interval is capped at one minute).
		clock.Advance(30 * time.Second)
		l.Allow("a")
		if !l.lastCleanup.Equal(start) {
			t.Errorf("lastCleanup = %v after 30s, want unchanged %v", l.lastCleanup, start)
		}

		// 60s: the sweep runs, but no bucket is idle for a full 2m interval yet.
		clock.Advance(30 * time.Second)
		l.Allow("b")
		if want := start.Add(time.Minute); !l.lastCleanup.Equal(want) {
			t.Errorf("lastCleanup = %v at 60s, want %v", l.lastCleanup, want)
		}
		if got := bucketKeys(l); len(got) != 2 || !got["a"] || !got["b"] {
			t.Errorf("buckets at 60s = %v, want {a, b}", got)
		}

		// 2m: sweep runs again; "a" has been idle for 1m30s (< 2m), "b" for 1m.
		clock.Advance(time.Minute)
		l.Allow("c")
		if got := bucketKeys(l); len(got) != 3 || !got["a"] || !got["b"] || !got["c"] {
			t.Errorf("buckets at 2m = %v, want {a, b, c}", got)
		}

		// 3m: sweep runs again; "a" idle 2m30s and "b" idle 2m are pruned,
		// "c" idle 1m is kept.
		clock.Advance(time.Minute)
		l.Allow("d")
		got := bucketKeys(l)
		want := map[string]bool{"c": true, "d": true}
		if len(got) != len(want) || !got["c"] || !got["d"] {
			t.Errorf("buckets at 3m = %v, want %v", got, want)
		}
		if wantCleanup := start.Add(3 * time.Minute); !l.lastCleanup.Equal(wantCleanup) {
			t.Errorf("lastCleanup = %v at 3m, want %v", l.lastCleanup, wantCleanup)
		}
	})

	t.Run("cleanup works when the fake clock starts at zero time", func(t *testing.T) {
		clock := newZeroFakeClock()
		l := newTestLimiter(clock, 2, time.Second)

		l.Allow("old")
		clock.Advance(time.Second)
		l.Allow("new")

		got := bucketKeys(l)
		if got["old"] {
			t.Errorf("buckets = %v, want 'old' pruned", got)
		}
		if !got["new"] {
			t.Errorf("buckets = %v, want 'new' present", got)
		}
	})

	t.Run("new Allow works after an idle bucket is pruned", func(t *testing.T) {
		clock := newFakeClock()
		l := newTestLimiter(clock, 2, time.Second)

		// Drain the bucket, then leave it idle well past the interval.
		l.Allow("client")
		l.Allow("client")
		clock.Advance(5 * time.Second)

		d := l.Allow("client")
		if !d.Allowed || d.Remaining != 1 {
			t.Fatalf("after idle: Allowed = %v, Remaining = %d, want true, 1 (fresh bucket)", d.Allowed, d.Remaining)
		}
	})

	t.Run("map stays bounded as clients come and go", func(t *testing.T) {
		clock := newFakeClock()
		l := newTestLimiter(clock, 2, time.Second)

		maxSeen := 0
		for i := 0; i < 50; i++ {
			l.Allow(fmt.Sprintf("client-%d", i))
			if got := bucketCount(l); got > maxSeen {
				maxSeen = got
			}
			clock.Advance(time.Second)
		}
		l.Allow("final")
		maxSeen = max(maxSeen, bucketCount(l))

		if maxSeen > 2 {
			t.Errorf("max tracked buckets = %d, want <= 2 while clients churn each interval", maxSeen)
		}
		got := bucketKeys(l)
		if len(got) != 1 || !got["final"] {
			t.Errorf("buckets after churn = %v, want only 'final'", got)
		}
	})
}

func TestNewPanicsOnInvalidConfig(t *testing.T) {
	tests := []struct {
		name     string
		limit    int
		interval time.Duration
	}{
		{name: "zero limit", limit: 0, interval: time.Second},
		{name: "negative limit", limit: -1, interval: time.Second},
		{name: "zero interval", limit: 1, interval: 0},
		{name: "negative interval", limit: 1, interval: -time.Second},
		{name: "both invalid", limit: -5, interval: -time.Minute},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var panicked bool
			func() {
				defer func() { panicked = recover() != nil }()
				New(tt.limit, tt.interval)
			}()
			if !panicked {
				t.Errorf("New(%d, %v) did not panic", tt.limit, tt.interval)
			}
		})
	}

	t.Run("minimum valid configuration", func(t *testing.T) {
		clock := newFakeClock()
		l := New(1, time.Nanosecond, WithClock(clock.Now))
		if d := l.Allow("key"); !d.Allowed || d.Limit != 1 || d.Remaining != 0 {
			t.Errorf("Allow with minimum config = %+v, want allowed with limit 1", d)
		}
	})
}

// TestAllowWithinEpsilonOfRefill covers the floating-point tolerance at an
// almost-complete refill: with the default 60/minute bucket, 999,999,999ns
// refills 0.999999999 tokens, which the epsilon tolerance treats as a full
// token. The request is allowed and the negative remainder is clamped to zero.
func TestAllowWithinEpsilonOfRefill(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 60, time.Minute)

	for i := 0; i < 60; i++ {
		if !l.Allow("client").Allowed {
			t.Fatalf("initial request %d denied, want allowed", i+1)
		}
	}

	clock.Advance(999999999 * time.Nanosecond)
	d := l.Allow("client")
	if !d.Allowed {
		t.Fatalf("request within epsilon of a token: Allowed = false, RetryAfter = %v; want allowed", d.RetryAfter)
	}
	if d.Remaining != 0 {
		t.Errorf("Remaining = %d, want 0", d.Remaining)
	}
	if d.RetryAfter != 0 {
		t.Errorf("RetryAfter = %v on allow, want 0", d.RetryAfter)
	}

	// The bucket is now empty: the next request is denied.
	if d := l.Allow("client"); d.Allowed {
		t.Error("request after consuming the epsilon-refilled token: Allowed = true, want false")
	}
}

// TestAllowVeryLongIntervalRetryAfterDoesNotOverflow covers limit 1 with an
// interval near the maximum time.Duration. The raw wait reaches 2^63 ns, which
// is out of int64 range; the limiter must clamp it to the maximum duration
// instead of relying on implementation-defined float-to-int conversion.
func TestAllowVeryLongIntervalRetryAfterDoesNotOverflow(t *testing.T) {
	clock := newFakeClock()
	interval := time.Duration(math.MaxInt64)
	l := newTestLimiter(clock, 1, interval)

	if !l.Allow("client").Allowed {
		t.Fatal("initial request denied, want allowed")
	}
	d := l.Allow("client")
	if d.Allowed {
		t.Fatal("second request allowed, want denied")
	}
	if d.RetryAfter != interval {
		t.Errorf("RetryAfter = %v, want clamped %v", d.RetryAfter, interval)
	}
	if got := d.RetryAfterSeconds(); got < 2 {
		t.Errorf("RetryAfterSeconds() = %d, want a value derived from the long interval", got)
	}
}

// TestAllowRetryAfterJustBeforeRefill covers a denial whose remaining deficit
// is under one nanosecond: the raw RetryAfter is clamped to a positive value
// and the header-facing RetryAfterSeconds still rounds up to 1.
func TestAllowRetryAfterJustBeforeRefill(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 60, 10*time.Second) // one token per ~166.67ms

	for i := 0; i < 60; i++ {
		if !l.Allow("client").Allowed {
			t.Fatalf("initial request %d denied, want allowed", i+1)
		}
	}

	// 166,666,666ns refills 0.999999996 tokens: just short of one token, with
	// a deficit of 4e-9 tokens (~0.67ns of refill time).
	clock.Advance(166666666 * time.Nanosecond)
	d := l.Allow("client")
	if d.Allowed {
		t.Fatal("request just before the token completes: Allowed = true, want false")
	}
	if d.RetryAfter != time.Nanosecond {
		t.Errorf("RetryAfter = %v, want clamped %v", d.RetryAfter, time.Nanosecond)
	}
	if got := d.RetryAfterSeconds(); got != 1 {
		t.Errorf("RetryAfterSeconds() = %d, want 1", got)
	}

	// Two nanoseconds later the token has completed and is consumed.
	clock.Advance(2 * time.Nanosecond)
	if d := l.Allow("client"); !d.Allowed || d.Remaining != 0 {
		t.Fatalf("after refill: Allowed = %v, Remaining = %d, want true, 0", d.Allowed, d.Remaining)
	}
}

func TestDecisionRetryAfterSeconds(t *testing.T) {
	tests := []struct {
		name string
		wait time.Duration
		want int
	}{
		{"zero", 0, 1},
		{"negative", -time.Second, 1},
		{"sub-second", 500 * time.Millisecond, 1},
		{"exact second", time.Second, 1},
		{"one millisecond over", time.Second + time.Millisecond, 2},
		{"two seconds", 2 * time.Second, 2},
		{"fractional seconds round up", 2500 * time.Millisecond, 3},
		{"one minute", time.Minute, 60},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Decision{RetryAfter: tt.wait}).RetryAfterSeconds(); got != tt.want {
				t.Errorf("RetryAfterSeconds(%v) = %d, want %d", tt.wait, got, tt.want)
			}
		})
	}
}

func TestAllowRetryAfterProportions(t *testing.T) {
	tests := []struct {
		name          string
		limit         int
		interval      time.Duration
		wantSeconds   int
		wantRawIn     time.Duration // lower bound for RetryAfter
		wantRawAtMost time.Duration // upper bound for RetryAfter
	}{
		{
			name: "one request per minute", limit: 1, interval: time.Minute,
			wantSeconds: 60, wantRawIn: time.Minute, wantRawAtMost: time.Minute,
		},
		{
			name: "two per five seconds", limit: 2, interval: 5 * time.Second,
			wantSeconds: 3, wantRawIn: 2500 * time.Millisecond, wantRawAtMost: 2500 * time.Millisecond,
		},
		{
			name: "three per two seconds", limit: 3, interval: 2 * time.Second,
			wantSeconds: 1, wantRawIn: 666 * time.Millisecond, wantRawAtMost: 667 * time.Millisecond,
		},
		{
			name: "thirty per minute", limit: 30, interval: time.Minute,
			wantSeconds: 2, wantRawIn: 2 * time.Second, wantRawAtMost: 2 * time.Second,
		},
		{
			name: "sixty per minute", limit: 60, interval: time.Minute,
			wantSeconds: 1, wantRawIn: time.Second, wantRawAtMost: time.Second,
		},
		{
			name: "sixty per ten seconds", limit: 60, interval: 10 * time.Second,
			wantSeconds: 1, wantRawIn: 166 * time.Millisecond, wantRawAtMost: 167 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := newFakeClock()
			l := newTestLimiter(clock, tt.limit, tt.interval)
			for i := 0; i < tt.limit; i++ {
				if d := l.Allow("client"); !d.Allowed {
					t.Fatalf("request %d denied during initial burst", i+1)
				}
			}
			d := l.Allow("client")
			if d.Allowed {
				t.Fatal("request after burst allowed, want denied")
			}
			if d.Limit != tt.limit || d.Remaining != 0 {
				t.Errorf("decision = {Limit: %d, Remaining: %d}, want {%d, 0}", d.Limit, d.Remaining, tt.limit)
			}
			if d.RetryAfter < tt.wantRawIn || d.RetryAfter > tt.wantRawAtMost {
				t.Errorf("RetryAfter = %v, want in [%v, %v]", d.RetryAfter, tt.wantRawIn, tt.wantRawAtMost)
			}
			if got := d.RetryAfterSeconds(); got != tt.wantSeconds {
				t.Errorf("RetryAfterSeconds() = %d, want %d", got, tt.wantSeconds)
			}
		})
	}
}

// TestAllowClockMovingBackwards pins monotonic behavior when an injected clock
// jumps backwards: no tokens are conjured, the bucket's reference timestamp is
// not rewound, and a later forward advance refills only the time elapsed since
// the bucket's real last use. Cleanup uses the same elapsed-time guard.
func TestAllowClockMovingBackwards(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 2, 10*time.Second) // one token per 5s

	for i := 0; i < 2; i++ {
		if d := l.Allow("client"); !d.Allowed {
			t.Fatalf("request %d: Allowed = false, want true", i+1)
		}
	}

	// Rewind 5s: the bucket stays empty and the retry delay is unchanged.
	clock.Advance(-5 * time.Second)
	d := l.Allow("client")
	if d.Allowed {
		t.Fatal("Allow with a rewound clock = true, want false")
	}
	if d.Remaining != 0 {
		t.Errorf("Remaining = %d, want 0", d.Remaining)
	}
	if d.RetryAfter != 5*time.Second {
		t.Errorf("RetryAfter = %v, want %v", d.RetryAfter, 5*time.Second)
	}
	if got := bucketCount(l); got != 1 {
		t.Errorf("bucket count after rewound clock = %d, want 1 (no early cleanup)", got)
	}

	// Move to t0+5s (10s after the rewound instant, 5s after the real last
	// use). Only the 5s since the real last use count, so exactly one token is
	// available; if the rewind had moved the bucket timestamp back, two would be.
	clock.Advance(10 * time.Second)
	d = l.Allow("client")
	if !d.Allowed || d.Remaining != 0 {
		t.Fatalf("after forward advance: Allowed = %v, Remaining = %d, want true, 0", d.Allowed, d.Remaining)
	}
	if d := l.Allow("client"); d.Allowed {
		t.Fatal("second Allow at the same instant = true, want false (only one token refilled)")
	}

	// A rewound clock must not prune a recently used bucket.
	clock.Advance(-time.Minute)
	if d := l.Allow("other"); !d.Allowed {
		t.Fatal("other client after rewind: Allowed = false, want true")
	}
	if got := bucketKeys(l); !got["client"] || !got["other"] {
		t.Errorf("buckets after rewind and new client = %v, want client and other retained", got)
	}
}

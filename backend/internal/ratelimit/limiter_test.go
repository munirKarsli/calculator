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

func newTestLimiter(clock *fakeClock, rps float64, burst int) *Limiter {
	return New(rps, burst, WithClock(clock.Now))
}

func TestAllowBurstThenDeny(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 1, 3)

	for i, wantRemaining := range []int{2, 1, 0} {
		d := l.Allow("key")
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

	d := l.Allow("key")
	if d.Allowed {
		t.Fatal("fourth request: Allowed = true, want false")
	}
	if d.Limit != 3 || d.Remaining != 0 {
		t.Errorf("denied decision = {Limit: %d, Remaining: %d}, want {3, 0}", d.Limit, d.Remaining)
	}
	if d.RetryAfter != time.Second {
		t.Errorf("RetryAfter = %v, want %v (one token at 1 token/sec)", d.RetryAfter, time.Second)
	}
}

func TestAllowRefill(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 2, 2) // burst 2, one token every 500ms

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

	// Long idle periods refill only up to the burst capacity.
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
	l := newTestLimiter(clock, 4, 3) // burst 3, one token every 250ms

	for i := 0; i < 3; i++ {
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
}

func TestAllowPerKeyIsolation(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 1, 2)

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
	l := newTestLimiter(clock, 1, 1)

	if !l.Allow("").Allowed {
		t.Fatal("first empty-key request denied, want allowed")
	}
	if l.Allow("").Allowed {
		t.Fatal("second empty-key request allowed, want denied (shared fallback bucket)")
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
	l := newTestLimiter(clock, 0.001, 5)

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
				if l.Allow(key).Allowed {
					allowed.Add(1)
				}
			}(key)
		}
	}
	wg.Wait()

	if got := allowed.Load(); got != wantAllows {
		t.Fatalf("allowed = %d, want %d (exactly the burst per key)", got, wantAllows)
	}
	for k := 0; k < keys; k++ {
		if d := l.Allow(fmt.Sprintf("key-%d", k)); d.Allowed {
			t.Errorf("key-%d allowed after its burst was exhausted", k)
		}
	}
}

func TestNewPanicsOnInvalidConfig(t *testing.T) {
	tests := []struct {
		name  string
		rps   float64
		burst int
	}{
		{"zero rps", 0, 1},
		{"negative rps", -1, 1},
		{"NaN rps", math.NaN(), 1},
		{"positive infinite rps", math.Inf(1), 1},
		{"negative infinite rps", math.Inf(-1), 1},
		{"zero burst", 1, 0},
		{"negative burst", 1, -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var panicked bool
			func() {
				defer func() { panicked = recover() != nil }()
				New(tt.rps, tt.burst)
			}()
			if !panicked {
				t.Errorf("New(%v, %d) did not panic", tt.rps, tt.burst)
			}
		})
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Decision{RetryAfter: tt.wait}).RetryAfterSeconds(); got != tt.want {
				t.Errorf("RetryAfterSeconds(%v) = %d, want %d", tt.wait, got, tt.want)
			}
		})
	}
}

package resultcache

import (
	"fmt"
	"runtime"
	"sync"
	"testing"
	"time"
)

// fakeClock is a manually advanced, concurrency-safe clock.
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

// newTestCache returns a cache with ttl and its fake clock.
func newTestCache(t *testing.T, ttl time.Duration) (*Cache, *fakeClock) {
	t.Helper()
	clock := newFakeClock()
	return New(ttl, WithClock(clock.Now)), clock
}

// entryCount reports the number of entries currently in the map (including
// expired entries that have not been swept yet). It locks the cache so
// white-box assertions are safe under -race.
func entryCount(c *Cache) int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}

// hasEntry reports whether the map currently contains key, without treating
// expiry as absence.
func hasEntry(c *Cache, key string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	_, ok := c.entries[key]
	return ok
}

func TestDefaultTTL(t *testing.T) {
	if DefaultTTL != 5*time.Minute {
		t.Errorf("DefaultTTL = %v, want %v", DefaultTTL, 5*time.Minute)
	}
}

func TestNewPanicsOnNonPositiveTTL(t *testing.T) {
	tests := []struct {
		name string
		ttl  time.Duration
	}{
		{name: "zero", ttl: 0},
		{name: "negative nanosecond", ttl: -time.Nanosecond},
		{name: "negative minute", ttl: -time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				New(tt.ttl)
			}()
			if recovered == nil {
				t.Fatalf("New(%v) did not panic", tt.ttl)
			}
			if msg, ok := recovered.(string); !ok || msg != "resultcache: ttl must be greater than 0" {
				t.Errorf("panic = %v, want ttl validation message", recovered)
			}
		})
	}
}

func TestNewIgnoresNilOptionsAndClock(t *testing.T) {
	t.Run("nil options", func(t *testing.T) {
		c := New(time.Minute, nil, WithClock(nil))
		c.Set("1 + 1", 2)
		if got, ok := c.Get("1 + 1"); !ok || got != 2 {
			t.Errorf("Get = (%v, %v), want (2, true)", got, ok)
		}
	})

	t.Run("custom clock is used", func(t *testing.T) {
		c, clock := newTestCache(t, time.Minute)
		c.Set("k", 1)
		clock.Advance(time.Minute)
		if got, ok := c.Get("k"); ok || got != 0 {
			t.Errorf("Get after ttl = (%v, %v), want (0, false)", got, ok)
		}
	})
}

func TestGetMiss(t *testing.T) {
	c, _ := newTestCache(t, DefaultTTL)

	if got, ok := c.Get("missing"); ok || got != 0 {
		t.Errorf("Get(missing) = (%v, %v), want (0, false)", got, ok)
	}
	if n := entryCount(c); n != 0 {
		t.Errorf("entry count = %d after miss, want 0", n)
	}
}

func TestGetHit(t *testing.T) {
	c, _ := newTestCache(t, DefaultTTL)

	c.Set("1 + 1", 2)
	c.Set("0 * 5", 0)
	c.Set("2 - 5", -3)
	c.Set("", 7)

	tests := []struct {
		key  string
		want float64
	}{
		{key: "1 + 1", want: 2},
		{key: "0 * 5", want: 0},
		{key: "2 - 5", want: -3},
		{key: "", want: 7},
	}
	for _, tt := range tests {
		got, ok := c.Get(tt.key)
		if !ok || got != tt.want {
			t.Errorf("Get(%q) = (%v, %v), want (%v, true)", tt.key, got, ok, tt.want)
		}
	}
	if n := entryCount(c); n != len(tests) {
		t.Errorf("entry count = %d, want %d", n, len(tests))
	}
}

// TestExpiryBoundary pins the exact-5m contract: valid strictly before ttl,
// expired exactly at ttl (now >= expiresAt), and never returned as a hit.
func TestExpiryBoundary(t *testing.T) {
	c, clock := newTestCache(t, DefaultTTL)
	c.Set("1 + 1", 2)

	clock.Advance(DefaultTTL - time.Nanosecond)
	if got, ok := c.Get("1 + 1"); !ok || got != 2 {
		t.Errorf("Get 1ns before expiry = (%v, %v), want (2, true)", got, ok)
	}

	clock.Advance(time.Nanosecond) // now exactly expiresAt
	if got, ok := c.Get("1 + 1"); ok || got != 0 {
		t.Errorf("Get at exactly 5m = (%v, %v), want (0, false)", got, ok)
	}
	if hasEntry(c, "1 + 1") {
		t.Error("expired entry remained in the map after Get")
	}
	if got, ok := c.Get("1 + 1"); ok || got != 0 {
		t.Errorf("second Get after expiry = (%v, %v), want (0, false)", got, ok)
	}
}

func TestSetOverwriteRefreshesTTL(t *testing.T) {
	c, clock := newTestCache(t, DefaultTTL)
	c.Set("k", 1)

	clock.Advance(4 * time.Minute)
	c.Set("k", 2) // overwrites value and restarts the 5m TTL

	clock.Advance(4 * time.Minute) // 8m after the first Set, 4m after the second
	if got, ok := c.Get("k"); !ok || got != 2 {
		t.Errorf("Get after overwrite = (%v, %v), want (2, true)", got, ok)
	}

	clock.Advance(time.Minute - time.Nanosecond) // 1ns before the refreshed expiry
	if got, ok := c.Get("k"); !ok || got != 2 {
		t.Errorf("Get 1ns before refreshed expiry = (%v, %v), want (2, true)", got, ok)
	}

	clock.Advance(time.Nanosecond) // exactly 5m after the overwrite
	if got, ok := c.Get("k"); ok || got != 0 {
		t.Errorf("Get at refreshed expiry = (%v, %v), want (0, false)", got, ok)
	}

	// An expired key can be overwritten; the new entry is immediately valid.
	c.Set("k", 3)
	if got, ok := c.Get("k"); !ok || got != 3 {
		t.Errorf("Get after overwriting expired key = (%v, %v), want (3, true)", got, ok)
	}
}

// TestExactExpressionKeysIndependent pins that keys are compared exactly:
// whitespace variants and different set times are independent entries.
func TestExactExpressionKeysIndependent(t *testing.T) {
	c, clock := newTestCache(t, DefaultTTL)

	keys := []struct {
		key  string
		want float64
	}{
		{key: "1+1", want: 2},
		{key: "1 + 1", want: 3},
		{key: " 1+1 ", want: 4},
		{key: "1+1 ", want: 5},
		{key: "1 + 1 ", want: 6},
	}
	for _, k := range keys {
		c.Set(k.key, k.want)
	}
	for _, k := range keys {
		if got, ok := c.Get(k.key); !ok || got != k.want {
			t.Errorf("Get(%q) = (%v, %v), want (%v, true)", k.key, got, ok, k.want)
		}
	}
	if n := entryCount(c); n != len(keys) {
		t.Errorf("entry count = %d, want %d distinct exact keys", n, len(keys))
	}

	// Different set times expire independently.
	c.Set("first", 1)
	clock.Advance(time.Minute)
	c.Set("second", 2)
	clock.Advance(4 * time.Minute) // 5m after "first", 4m after "second"

	if _, ok := c.Get("first"); ok {
		t.Error(`Get("first") = hit at 5m, want miss`)
	}
	if got, ok := c.Get("second"); !ok || got != 2 {
		t.Errorf(`Get("second") = (%v, %v), want (2, true)`, got, ok)
	}
	if hasEntry(c, "first") || !hasEntry(c, "second") {
		t.Errorf("entries after lazy expiry: first=%v second=%v, want first=false second=true", hasEntry(c, "first"), hasEntry(c, "second"))
	}
}

// TestLazyExpiredRemovalWithoutFullSweep isolates lazy deletion: when the sweep
// interval has not elapsed, Get still removes the expired key it looked up but
// leaves other (even expired) entries alone.
func TestLazyExpiredRemovalWithoutFullSweep(t *testing.T) {
	c, clock := newTestCache(t, DefaultTTL)

	c.Set("a", 1) // t0, expires t0+5m
	clock.Advance(4*time.Minute + 30*time.Second)
	c.Set("b", 2) // sweep runs here (t0+4m30s); b expires t0+9m30s

	clock.Advance(30 * time.Second) // t0+5m: a expired, b valid
	if got, ok := c.Get("a"); ok || got != 0 {
		t.Errorf("Get(a) = (%v, %v), want (0, false)", got, ok)
	}
	if hasEntry(c, "a") {
		t.Error("expired key a was not lazily removed by Get")
	}
	if !hasEntry(c, "b") {
		t.Error("valid key b was removed during an expired lookup")
	}
	if got, ok := c.Get("b"); !ok || got != 2 {
		t.Errorf("Get(b) = (%v, %v), want (2, true)", got, ok)
	}
	if n := entryCount(c); n != 1 {
		t.Errorf("entry count = %d, want 1", n)
	}
}

// TestSweepOnSet verifies that Set sweeps expired entries (including ones that
// expire exactly at the current instant) while preserving entries that are still
// valid.
func TestSweepOnSet(t *testing.T) {
	c, clock := newTestCache(t, 2*time.Minute)

	c.Set("expired", 1) // t0, expires t0+2m
	clock.Advance(time.Minute)
	c.Set("valid", 2) // t0+1m: sweep runs; valid expires t0+3m

	clock.Advance(time.Minute) // t0+2m: "expired" expires now, "valid" still valid
	c.Set("new", 3)            // sweep runs: removes expired, preserves valid, inserts new

	if hasEntry(c, "expired") {
		t.Error("expired entry survived the sweep triggered by Set")
	}
	if !hasEntry(c, "valid") {
		t.Error("valid entry was removed by the sweep triggered by Set")
	}
	if !hasEntry(c, "new") {
		t.Error("newly written entry is missing after Set")
	}
	if n := entryCount(c); n != 2 {
		t.Errorf("entry count = %d, want 2 (valid + new)", n)
	}
	if got, ok := c.Get("valid"); !ok || got != 2 {
		t.Errorf("Get(valid) = (%v, %v), want (2, true)", got, ok)
	}
	if got, ok := c.Get("new"); !ok || got != 3 {
		t.Errorf("Get(new) = (%v, %v), want (3, true)", got, ok)
	}
	if got, ok := c.Get("expired"); ok || got != 0 {
		t.Errorf("Get(expired) = (%v, %v), want (0, false)", got, ok)
	}
}

// TestSweepOnGetMiss verifies that a miss triggers the opportunistic sweep,
// removing expired entries while keeping valid ones.
func TestSweepOnGetMiss(t *testing.T) {
	c, clock := newTestCache(t, 2*time.Minute)

	c.Set("expired", 1) // t0, expires t0+2m
	clock.Advance(time.Minute)
	c.Set("valid", 2) // t0+1m: sweep runs; valid expires t0+3m

	clock.Advance(time.Minute) // t0+2m
	if got, ok := c.Get("missing"); ok || got != 0 {
		t.Errorf("Get(missing) = (%v, %v), want (0, false)", got, ok)
	}

	if hasEntry(c, "expired") {
		t.Error("expired entry survived the sweep triggered by a Get miss")
	}
	if !hasEntry(c, "valid") {
		t.Error("valid entry was removed by the sweep triggered by a Get miss")
	}
	if got, ok := c.Get("valid"); !ok || got != 2 {
		t.Errorf("Get(valid) = (%v, %v), want (2, true)", got, ok)
	}
	if n := entryCount(c); n != 1 {
		t.Errorf("entry count = %d, want 1", n)
	}
}

// TestSweepOnExpiredGet verifies that an expired Get sweeps the rest of the map.
func TestSweepOnExpiredGet(t *testing.T) {
	c, clock := newTestCache(t, 2*time.Minute)

	c.Set("a", 1)
	c.Set("b", 2)
	clock.Advance(2 * time.Minute)

	if _, ok := c.Get("a"); ok {
		t.Error("Get(a) = hit at expiry, want miss")
	}
	if hasEntry(c, "a") || hasEntry(c, "b") {
		t.Errorf("entries after expired Get: a=%v b=%v, want both swept", hasEntry(c, "a"), hasEntry(c, "b"))
	}
	if n := entryCount(c); n != 0 {
		t.Errorf("entry count = %d, want 0", n)
	}
	if _, ok := c.Get("b"); ok {
		t.Error("Get(b) = hit after sweep, want miss")
	}
}

// TestSweepIntervalCappedAtOneMinute verifies that a long TTL still sweeps at
// most once per minute: an entry that expired 1 minute after the previous sweep
// is removed even though less than the 5m TTL has passed since that sweep.
func TestSweepIntervalCappedAtOneMinute(t *testing.T) {
	c, clock := newTestCache(t, DefaultTTL)

	c.Set("a", 1) // t0, expires t0+5m
	clock.Advance(4 * time.Minute)
	c.Set("b", 2) // sweep at t0+4m; b expires t0+9m

	clock.Advance(time.Minute) // t0+5m: a expires exactly now
	c.Set("c", 3)              // sweep runs because min(5m, 1m) = 1m has elapsed

	if hasEntry(c, "a") {
		t.Error("expired entry a survived: sweep interval should be capped at 1m for a 5m TTL")
	}
	if !hasEntry(c, "b") {
		t.Error("valid entry b was removed by the sweep")
	}
	if !hasEntry(c, "c") {
		t.Error("new entry c is missing")
	}
	if n := entryCount(c); n != 2 {
		t.Errorf("entry count = %d, want 2", n)
	}
}

// TestSweepRunsAtMostOncePerInterval proves the frequency bound for TTLs below
// one minute: an expired entry can remain until the interval elapses, while the
// key being looked up is always removed lazily.
func TestSweepRunsAtMostOncePerInterval(t *testing.T) {
	c, clock := newTestCache(t, 30*time.Second)

	c.Set("a", 1) // t0, expires t0+30s
	c.Set("b", 2) // t0, expires t0+30s

	clock.Advance(11 * time.Second)
	c.Set("e", 5) // t0+11s: no sweep (11s < 30s); expires t0+41s
	c.Set("f", 6) // t0+11s; expires t0+41s

	clock.Advance(24 * time.Second) // t0+35s
	c.Set("c", 3)                   // sweep runs (35s >= 30s): removes a, b; keeps e, f; c expires t0+65s

	if hasEntry(c, "a") || hasEntry(c, "b") {
		t.Error("expired entries a/b survived the sweep at t0+35s")
	}
	if !hasEntry(c, "e") || !hasEntry(c, "f") || !hasEntry(c, "c") {
		t.Error("valid entries e/f/c were removed by the sweep at t0+35s")
	}

	clock.Advance(7 * time.Second) // t0+42s: e and f expired at t0+41s; c valid; only 7s since last sweep
	if got, ok := c.Get("e"); ok || got != 0 {
		t.Errorf("Get(e) = (%v, %v), want (0, false)", got, ok)
	}
	if hasEntry(c, "e") {
		t.Error("expired key e was not lazily removed")
	}
	if !hasEntry(c, "f") {
		t.Error("expired key f was swept before the 30s interval elapsed (sweep frequency not bounded)")
	}
	// A valid hit must not sweep: expired f is still present before this Get and
	// must remain afterwards.
	if !hasEntry(c, "f") {
		t.Fatal("expired f was swept before the valid hit on c")
	}
	if got, ok := c.Get("c"); !ok || got != 3 {
		t.Errorf("Get(c) = (%v, %v), want (3, true)", got, ok)
	}
	if !hasEntry(c, "f") {
		t.Error("valid hit on c triggered a sweep and removed expired f")
	}

	clock.Advance(23 * time.Second) // t0+65s: c expires exactly now; 30s since the t0+35s sweep
	if got, ok := c.Get("missing"); ok || got != 0 {
		t.Errorf("Get(missing) = (%v, %v), want (0, false)", got, ok)
	}
	if hasEntry(c, "f") || hasEntry(c, "c") {
		t.Errorf("entries after sweep at t0+65s: f=%v c=%v, want both removed", hasEntry(c, "f"), hasEntry(c, "c"))
	}
	if n := entryCount(c); n != 0 {
		t.Errorf("entry count = %d, want 0", n)
	}
}

// TestZeroTimeClock pins cleanup initialization when an injected fake clock
// starts at the zero time (where lastSweep zero must not be mistaken for an
// uninitialized timer or vice versa).
func TestZeroTimeClock(t *testing.T) {
	clock := &fakeClock{now: time.Time{}}
	c := New(DefaultTTL, WithClock(clock.Now))

	c.Set("a", 1)
	clock.Advance(DefaultTTL - time.Nanosecond)
	if got, ok := c.Get("a"); !ok || got != 1 {
		t.Errorf("Get 1ns before expiry = (%v, %v), want (1, true)", got, ok)
	}
	clock.Advance(time.Nanosecond)
	if _, ok := c.Get("a"); ok {
		t.Error("Get at expiry = hit, want miss")
	}
	if hasEntry(c, "a") {
		t.Error("expired entry remained after Get")
	}

	// A subsequent write/expiry cycle keeps working from the zero-time origin.
	c.Set("b", 2)
	clock.Advance(DefaultTTL)
	if _, ok := c.Get("b"); ok {
		t.Error("Get(b) at expiry = hit, want miss")
	}
	if n := entryCount(c); n != 0 {
		t.Errorf("entry count = %d, want 0", n)
	}
}

// TestMemoryBoundedUnderWrites writes far more distinct keys than the TTL can
// hold and advances the clock continuously: repeated sweeps must keep the map
// bounded instead of growing with total writes.
func TestMemoryBoundedUnderWrites(t *testing.T) {
	c, clock := newTestCache(t, 10*time.Second)

	const writes = 500
	for i := 0; i < writes; i++ {
		clock.Advance(time.Second)
		c.Set(fmt.Sprintf("k%d", i), float64(i))
	}

	// At most one TTL worth of live entries plus one 10s sweep window of
	// expired ones can remain; the total is far below the 500 writes.
	if n := entryCount(c); n > 20 {
		t.Errorf("entry count = %d after %d writes, want <= 20 (bounded memory)", n, writes)
	}
	if got, ok := c.Get(fmt.Sprintf("k%d", writes-1)); !ok || got != float64(writes-1) {
		t.Errorf("latest entry Get = (%v, %v), want (%d, true)", got, ok, writes-1)
	}
	if _, ok := c.Get("k0"); ok {
		t.Error("ancient entry k0 is still cached")
	}
}

// TestConcurrentReadsAndWrites hammers the read-lock hit path and the write lock
// concurrently with a fixed clock (so every key stays valid) under -race.
func TestConcurrentReadsAndWrites(t *testing.T) {
	c, _ := newTestCache(t, DefaultTTL)
	const keys = 4
	for i := 0; i < keys; i++ {
		c.Set(fmt.Sprintf("k%d", i), float64(i))
	}

	const (
		goroutines = 8
		iterations = 200
	)
	var wg sync.WaitGroup
	errCh := make(chan string, 1)
	report := func(msg string) {
		select {
		case errCh <- msg:
		default:
		}
	}
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < iterations; i++ {
				key := fmt.Sprintf("k%d", (g+i)%keys)
				if g%2 == 0 {
					c.Set(key, float64(g*1000+i))
					continue
				}
				if _, ok := c.Get(key); !ok {
					report("Get missed a key that is always valid at a fixed clock")
					return
				}
			}
		}(g)
	}
	wg.Wait()
	close(errCh)
	for msg := range errCh {
		t.Fatal(msg)
	}
	if n := entryCount(c); n != keys {
		t.Errorf("entry count = %d, want %d", n, keys)
	}
}

// TestConcurrentClockAdvanceAndSweeps runs reads, writes, clock advancement, and
// therefore expiration/sweeps concurrently, then forces a final sweep and checks
// that every surviving entry is valid and expired entries were reclaimed.
func TestConcurrentClockAdvanceAndSweeps(t *testing.T) {
	c, clock := newTestCache(t, 2*time.Minute)
	const keys = 10
	for i := 0; i < keys; i++ {
		c.Set(fmt.Sprintf("k%d", i), float64(i))
	}

	var wg sync.WaitGroup
	// Writers and readers run concurrently with a clock that advances past TTLs.
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				key := fmt.Sprintf("k%d", (g+i)%keys)
				if g%2 == 0 {
					c.Set(key, float64(g*1000+i))
				} else {
					c.Get(key) // may hit or miss as the clock advances
				}
			}
		}(g)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 10; i++ {
			clock.Advance(30 * time.Second)
			runtime.Gosched()
		}
	}()
	wg.Wait()

	// Everything written above is now long expired. A final write plus sweep
	// must reclaim all of it and leave only the fresh sentinel entry.
	clock.Advance(10 * time.Minute)
	c.Set("sentinel", 1)

	if n := entryCount(c); n != 1 {
		t.Errorf("entry count after final sweep = %d, want 1", n)
	}
	if got, ok := c.Get("sentinel"); !ok || got != 1 {
		t.Errorf("Get(sentinel) = (%v, %v), want (1, true)", got, ok)
	}

	// Every surviving entry must be unexpired at the current clock time.
	now := clock.Now()
	c.mu.RLock()
	for key, e := range c.entries {
		if !now.Before(e.expiresAt) {
			t.Errorf("expired entry %q survived the final sweep (expiresAt %v, now %v)", key, e.expiresAt, now)
		}
	}
	c.mu.RUnlock()
}

// TestHitsDoNotRefreshTTL pins that the TTL is fixed from the Set that stored
// the entry: repeated valid hits do not extend it.
func TestHitsDoNotRefreshTTL(t *testing.T) {
	c, clock := newTestCache(t, DefaultTTL)
	c.Set("k", 42)

	clock.Advance(4 * time.Minute)
	if got, ok := c.Get("k"); !ok || got != 42 {
		t.Fatalf("Get at 4m = (%v, %v), want (42, true)", got, ok)
	}

	clock.Advance(59 * time.Second) // 4m59s after Set
	if got, ok := c.Get("k"); !ok || got != 42 {
		t.Fatalf("Get at 4m59s = (%v, %v), want (42, true)", got, ok)
	}

	// Exactly 5m after the original Set: if either hit had refreshed the TTL,
	// the entry would still be valid here.
	clock.Advance(time.Second)
	if got, ok := c.Get("k"); ok || got != 0 {
		t.Errorf("Get at 5m after repeated hits = (%v, %v), want (0, false)", got, ok)
	}
}

// countingClock records how many times the cache reads the clock.
type countingClock struct {
	mu    sync.Mutex
	now   time.Time
	calls int
}

func (c *countingClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	return c.now
}

func (c *countingClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func (c *countingClock) Calls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
}

func (c *countingClock) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = 0
}

// TestClockReadOncePerOperation pins that each Get or Set observes one instant:
// the clock is read exactly once per call, including on miss and expired paths.
func TestClockReadOncePerOperation(t *testing.T) {
	clock := &countingClock{now: time.Unix(1_700_000_000, 0)}
	c := New(DefaultTTL, WithClock(clock.Now))

	clock.Reset()
	c.Set("k", 1)
	if got := clock.Calls(); got != 1 {
		t.Errorf("Set clock reads = %d, want 1", got)
	}

	clock.Reset()
	if got, ok := c.Get("k"); !ok || got != 1 {
		t.Fatalf("Get(k) = (%v, %v), want (1, true)", got, ok)
	}
	if got := clock.Calls(); got != 1 {
		t.Errorf("hit Get clock reads = %d, want 1", got)
	}

	clock.Reset()
	if _, ok := c.Get("missing"); ok {
		t.Error("Get(missing) = hit, want miss")
	}
	if got := clock.Calls(); got != 1 {
		t.Errorf("miss Get clock reads = %d, want 1", got)
	}

	clock.Advance(DefaultTTL)
	clock.Reset()
	if _, ok := c.Get("k"); ok {
		t.Error("expired Get = hit, want miss")
	}
	if got := clock.Calls(); got != 1 {
		t.Errorf("expired Get clock reads = %d, want 1", got)
	}
}

// Package resultcache implements a small, concurrency-safe, in-memory TTL cache
// for successful calculator results, keyed by the exact expression string.
//
// Entries expire after a fixed TTL (DefaultTTL is 5 minutes). Cleanup is lazy
// and unsupervised, mirroring the rate limiter: there is no background
// goroutine and no Close method. Looking up an expired key removes it, and a
// full sweep of expired entries runs opportunistically on writes and on
// misses/expired lookups, at most once per min(ttl, time.Minute). Sweeps only
// delete entries whose own expiry has passed, so unexpired entries are never
// evicted. State is per-process and is lost when the process restarts.
//
// Keys are exact expression strings: no whitespace, case, or formatting
// normalization is performed. Set overwrites an existing entry and restarts its
// TTL; Get never extends the TTL of a hit.
//
// The cache does not coalesce concurrent work and has no single-flight
// behavior: concurrent cold lookups for the same key may all miss, and the
// caller may compute the value more than once before the first Set lands.
// Completed results are shared by later lookups.
package resultcache

import (
	"sync"
	"time"
)

// DefaultTTL is how long a successful calculation result stays cached.
const DefaultTTL = 5 * time.Minute

// Clock returns the current time. Injecting a clock makes expiry and cleanup
// deterministic in tests. Each Get and Set call reads the clock at most once
// and uses that single instant for validity, deletion, sweep, and timestamps.
type Clock func() time.Time

// Option configures a Cache.
type Option func(*Cache)

// WithClock replaces the cache's time source. It is intended for tests.
// Passing a nil clock leaves the default unchanged.
func WithClock(clock Clock) Option {
	return func(c *Cache) {
		if clock != nil {
			c.now = clock
		}
	}
}

// maxCleanupInterval caps how often the full map is scanned for expired
// entries: TTLs shorter than a minute are swept at most once per TTL, longer
// ones once a minute.
const maxCleanupInterval = time.Minute

// entry is one cached result and the instant it expires.
type entry struct {
	result    float64
	expiresAt time.Time
}

// Cache is a concurrency-safe, fixed-TTL cache of results keyed by exact
// expression strings. The zero value is not usable; call New.
//
// An entry is valid while now is before expiresAt and expired once
// now >= expiresAt, so a result is valid for exactly ttl after the Set that
// stored it. Set on an existing key overwrites the result and restarts the TTL;
// Get on a hit does not refresh the TTL. Keys are compared byte-for-byte, so
// expressions that differ only in whitespace or formatting are independent.
//
// Valid hits take only the read lock and return the stored value without
// mutating the cache. Misses, expired lookups, writes, and sweeps take the
// write lock, so expired entries can be deleted and the sweep state updated
// without blocking concurrent hits on other keys. A miss releases the read lock
// before taking the write lock (there is no read-to-write lock upgrade).
//
// # Cleanup and memory
//
// Cleanup is lazy and has no background goroutine and no Close method. There is
// also no hard entry cap and no eviction of unexpired entries: memory is
// governed by the TTL and sweep interval, not by a fixed size limit.
//
//   - Get removes the requested entry when it has expired (and returns a miss).
//   - Set, and any Get that misses or finds an expired entry, opportunistically
//     sweeps the whole map, deleting every entry whose expiresAt has passed.
//     Sweeps run at most once per min(ttl, time.Minute); the first write or
//     miss initializes the sweep timer so an injected clock is honored even
//     when it starts at the zero time.
//   - Valid-hit Get calls never sweep. An idle cache, or a workload that makes
//     only valid hits, therefore retains expired entries in memory until the
//     next write, miss, or expired lookup (or until the Cache is garbage
//     collected when the process stops).
//
// Sweeps never remove unexpired entries. On an actively used cache, an expired
// entry is removed no later than the first sweep after its expiry, i.e. within
// one cleanup interval once a write, miss, or expired lookup occurs after that
// interval. Memory therefore tracks the unexpired entries plus the entries
// written during the last sweep interval (write volume × (ttl + sweep lag)),
// rather than growing without bound under continued writes.
type Cache struct {
	mu         sync.RWMutex
	ttl        time.Duration
	sweepEvery time.Duration
	now        Clock
	entries    map[string]entry
	lastSweep  time.Time
	sweepReady bool
}

// New returns a Cache whose entries expire after ttl. ttl must be greater than
// 0; New panics otherwise, since configuration or wiring must supply a
// positive duration (normally DefaultTTL).
//
// The cleanup sweep interval is min(ttl, time.Minute). Options are applied in
// order; nil options are ignored.
func New(ttl time.Duration, opts ...Option) *Cache {
	if ttl <= 0 {
		panic("resultcache: ttl must be greater than 0")
	}

	sweepEvery := ttl
	if sweepEvery > maxCleanupInterval {
		sweepEvery = maxCleanupInterval
	}

	c := &Cache{
		ttl:        ttl,
		sweepEvery: sweepEvery,
		now:        time.Now,
		entries:    make(map[string]entry),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Get returns the result cached for expression and whether it was present and
// unexpired at the current time. An expired entry is treated as a miss and is
// deleted.
//
// Get reads the clock once and uses that single instant for the validity check,
// deletion, and sweep, so one call observes a consistent time. A valid hit takes
// only the read lock and returns the stored value without mutating the cache.
// On a miss or expired lookup, Get releases the read lock before taking the
// write lock (there is no read-to-write lock upgrade). Under the write lock it
// deletes the requested entry only if it is still expired at the observed
// instant; it never deletes an entry that a concurrent Set refreshed. Such a
// racing lookup still reports a miss (linearized at the instant Get observed),
// while the refreshed value stays cached for later calls. The opportunistic
// sweep runs when its interval has elapsed. Get never refreshes the TTL of an
// entry.
//
// Get is safe for concurrent use.
func (c *Cache) Get(expression string) (float64, bool) {
	now := c.now()

	// Fast path: a valid entry needs only the read lock, so concurrent hits do
	// not serialize on the write lock or mutate the map.
	c.mu.RLock()
	e, ok := c.entries[expression]
	if ok && now.Before(e.expiresAt) {
		c.mu.RUnlock()
		return e.result, true
	}
	c.mu.RUnlock()

	// Slow path: miss or expired entry. The read lock has been released before
	// taking the write lock, so there is no lock upgrade.
	c.mu.Lock()
	defer c.mu.Unlock()

	// Delete the requested entry only if it is still expired at the instant this
	// call observed. A concurrent Set may have refreshed the key while this call
	// waited for the write lock; that unexpired entry must be kept (this lookup
	// linearizes at the observed instant and reports a miss, and the next lookup
	// sees the refreshed value).
	if e, ok := c.entries[expression]; ok && !now.Before(e.expiresAt) {
		delete(c.entries, expression)
	}
	c.maybeSweepLocked(now)
	return 0, false
}

// Set stores result for expression and restarts its TTL from the current time.
// Any existing entry for the same exact expression is overwritten, including an
// expired one. Set reads the clock once, runs the opportunistic sweep when its
// interval has elapsed, and then inserts the new entry (which always expires
// strictly after the observed instant, so it is never swept by the same call).
//
// Set is safe for concurrent use.
func (c *Cache) Set(expression string, result float64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now()
	c.maybeSweepLocked(now)
	c.entries[expression] = entry{result: result, expiresAt: now.Add(c.ttl)}
}

// maybeSweepLocked deletes every expired entry, but only when at least
// sweepEvery has elapsed since the previous sweep. The caller must hold c.mu
// for writing. The sweep timer is initialized on the first write or miss rather
// than in New so an injected clock is honored even when it starts at the zero
// time.
func (c *Cache) maybeSweepLocked(now time.Time) {
	if !c.sweepReady {
		c.sweepReady = true
		c.lastSweep = now
		return
	}
	if now.Sub(c.lastSweep) < c.sweepEvery {
		return
	}
	for key, e := range c.entries {
		// now >= expiresAt means expired; strictly-later expiry is kept.
		if !now.Before(e.expiresAt) {
			delete(c.entries, key)
		}
	}
	c.lastSweep = now
}

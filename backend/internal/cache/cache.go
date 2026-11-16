// Package cache is the speed layer: an in-memory TTL cache with request
// coalescing (singleflight) and stale-while-revalidate.
//
//	age < fresh            → served from memory, no upstream call
//	fresh ≤ age < fresh+stale → served from memory instantly, refreshed in background
//	older                  → fetched (concurrent callers share one upstream call)
//	fetch fails            → last good value served if younger than keepOnError
//
// Upstream fetches run detached from the caller's context so a cancelled
// browser request never aborts a fetch other callers are waiting on.
package cache

import (
	"context"
	"errors"
	"sync"
	"time"

	"moneybloom/internal/market"
)

const (
	fetchTimeout  = 25 * time.Second
	negativeTTL   = 2 * time.Minute // how long ErrNotFound is remembered
	keepOnError   = 24 * time.Hour  // serve last good value this long if upstream breaks
	janitorPeriod = 5 * time.Minute
)

type entry struct {
	val     any
	err     error // only ErrNotFound is cached
	fetched time.Time
	fresh   time.Duration
	stale   time.Duration
}

type call struct {
	done chan struct{}
	val  any
	err  error
}

type Cache struct {
	mu    sync.Mutex
	items map[string]*entry
	calls map[string]*call
	now   func() time.Time
}

func New() *Cache {
	c := &Cache{items: map[string]*entry{}, calls: map[string]*call{}, now: time.Now}
	go c.janitor()
	return c
}

// Policy is how long a value is fresh, then how long it may be served stale
// while a background refresh runs.
type Policy struct {
	Fresh time.Duration
	Stale time.Duration
}

// Get returns the cached value for key, or calls fn to produce it.
func Get[T any](ctx context.Context, c *Cache, key string, p Policy, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	now := c.now()

	c.mu.Lock()
	e := c.items[key]
	if e != nil {
		age := now.Sub(e.fetched)
		if age < e.fresh {
			c.mu.Unlock()
			return unwrap[T](e)
		}
		if age < e.fresh+e.stale && e.err == nil {
			c.startLocked(key, p, wrap(fn)) // background refresh, deduped
			c.mu.Unlock()
			return unwrap[T](e)
		}
	}
	cl := c.startLocked(key, p, wrap(fn))
	c.mu.Unlock()

	select {
	case <-cl.done:
	case <-ctx.Done():
		return zero, ctx.Err()
	}
	if cl.err != nil {
		// Upstream failed: fall back to the last good value if we have one.
		c.mu.Lock()
		e := c.items[key]
		c.mu.Unlock()
		if e != nil && e.err == nil && now.Sub(e.fetched) < keepOnError {
			return unwrap[T](e)
		}
		return zero, cl.err
	}
	v, _ := cl.val.(T)
	return v, nil
}

// Peek returns a cached value without fetching (any age).
func Peek[T any](c *Cache, key string) (T, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var zero T
	e := c.items[key]
	if e == nil || e.err != nil {
		return zero, false
	}
	v, ok := e.val.(T)
	return v, ok
}

// Set stores a value directly (used by the stream poller to share results).
func Set[T any](c *Cache, key string, p Policy, v T) {
	c.mu.Lock()
	c.items[key] = &entry{val: v, fetched: c.now(), fresh: p.Fresh, stale: p.Stale}
	c.mu.Unlock()
}

func wrap[T any](fn func(context.Context) (T, error)) func(context.Context) (any, error) {
	return func(ctx context.Context) (any, error) { return fn(ctx) }
}

func unwrap[T any](e *entry) (T, error) {
	var zero T
	if e.err != nil {
		return zero, e.err
	}
	v, _ := e.val.(T)
	return v, nil
}

// startLocked starts (or joins) the upstream call for key. c.mu must be held.
func (c *Cache) startLocked(key string, p Policy, fn func(context.Context) (any, error)) *call {
	if cl, ok := c.calls[key]; ok {
		return cl
	}
	cl := &call{done: make(chan struct{})}
	c.calls[key] = cl
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
		defer cancel()
		v, err := fn(ctx)

		c.mu.Lock()
		switch {
		case err == nil:
			c.items[key] = &entry{val: v, fetched: c.now(), fresh: p.Fresh, stale: p.Stale}
		case errors.Is(err, market.ErrNotFound):
			c.items[key] = &entry{err: market.ErrNotFound, fetched: c.now(), fresh: negativeTTL}
		}
		delete(c.calls, key)
		c.mu.Unlock()

		cl.val, cl.err = v, err
		close(cl.done)
	}()
	return cl
}

func (c *Cache) janitor() {
	t := time.NewTicker(janitorPeriod)
	defer t.Stop()
	for range t.C {
		now := c.now()
		c.mu.Lock()
		for k, e := range c.items {
			if now.Sub(e.fetched) > e.fresh+e.stale+keepOnError {
				delete(c.items, k)
			}
		}
		c.mu.Unlock()
	}
}

// Len is the number of cached entries (for /api/health).
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items)
}

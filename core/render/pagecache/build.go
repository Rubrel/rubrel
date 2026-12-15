package pagecache

import (
	"context"
	"sync"
	"sync/atomic"
)

// Store is a page cache: the in-process Cache of one instance, or the Valkey one instances share.
type Store interface {
	// Get returns the item under key and whether it is fresh or stale. A store that cannot answer
	// answers Miss.
	Get(key string) (Item, State)
	// Build runs rebuild for key once at a time in this process: concurrent callers for the same key
	// share its result, so a popular page is rendered by one request, not by all. A rebuild that
	// succeeds is stored, unless a purge landed while it ran: the page may already be stale.
	Build(ctx context.Context, key string, rebuild func(context.Context) (Item, error)) (Item, error)
	// Purge removes every item tagged with any of the tags, whatever its age, and returns how many.
	Purge(tags ...string) int
}

// backend is what Build needs of a store besides the lookup.
type backend interface {
	// readEpoch returns the number of purges so far; a rebuild that sees it move while it ran may hold a
	// stale page.
	readEpoch(ctx context.Context) (int64, error)
	setUnlessPurged(ctx context.Context, key string, item Item, epoch int64)
	Remove(ctx context.Context, key string)
}

// flights are the rebuilds in progress of a process, and what they counted.
type flights struct {
	m                  sync.Map // key -> *flight
	rebuilds, failures atomic.Int64
}

// flight is one rebuild in progress; the requests that want the same key wait for it.
type flight struct {
	done chan struct{}
	item Item
	err  error
}

// build is Store.Build, on a backend.
func (c *flights) build(ctx context.Context, key string, rebuild func(context.Context) (Item, error), b backend) (Item, error) {
	f := &flight{done: make(chan struct{})}
	if existing, loaded := c.m.LoadOrStore(key, f); loaded {
		f = existing.(*flight)
		select {
		case <-f.done:
			return f.item, f.err
		case <-ctx.Done():
			return Item{}, ctx.Err()
		}
	}
	defer func() {
		c.m.Delete(key)
		close(f.done)
	}()
	c.rebuilds.Add(1)
	before, epochErr := b.readEpoch(ctx)
	f.item, f.err = rebuild(ctx)
	if f.err != nil {
		c.failures.Add(1)
		return Item{}, f.err
	}
	if f.item.Uncacheable {
		b.Remove(ctx, key) // the page is no longer what was stored under this key
	} else if epochErr == nil { // a page built while a purge ran may already be stale
		b.setUnlessPurged(ctx, key, f.item, before)
	}
	return f.item, nil
}

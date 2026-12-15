// Package pagecache is the full-page cache of ADR 0012: rendered public pages, tagged with the
// objects they were built from, purged by tag when one changes. This store lives in the process;
// the interface a Valkey store implements later is the same four methods.
//
// Items have a soft TTL, after which they are served while a single request rebuilds them, and a hard
// TTL, after which they are gone. A purge removes an item whatever its age: stale means old, never
// known to be wrong.
package pagecache

import (
	"container/list"
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// Item is a rendered page.
type Item struct {
	Status      int
	ContentType string
	// Location is where a redirect sends.
	Location string
	// Body is the whole document. It may carry the site's nonce placeholder; the caller substitutes it.
	Body []byte
	// Uncacheable marks a page built for this request only (an error page, a 404): Build returns it
	// without storing it.
	Uncacheable bool
	// Tags are the objects the page was built from (entry:<id>, collection:<handle>).
	Tags []string
}

// State tells how an item relates to its soft TTL.
type State int

// The states of a lookup.
const (
	Miss State = iota
	Fresh
	Stale
)

// Config sizes the cache. Zero values take the defaults.
type Config struct {
	// MaxBytes bounds the memory the items take (bodies, keys, tags and bookkeeping); the least
	// recently used items leave first. Default 48 MiB (ADR 0058).
	MaxBytes int64
	// SoftTTL and HardTTL default to one minute and one hour.
	SoftTTL, HardTTL time.Duration
	// Now is the clock, for tests.
	Now func() time.Time
}

// Stats are the counters behind the cache metrics (hit rate, purges, rebuilds).
type Stats struct {
	Hits, StaleHits, Misses, Purged, Rebuilds, RebuildFailures int64
	Items                                                      int
	Bytes                                                      int64
}

type entry struct {
	key    string
	item   Item
	stored time.Time
	size   int64
}

// entryOverhead is what an item takes besides its strings and its body: the entry, its list element
// and its slot in the map.
const (
	entryOverhead = 256
	// stringHeader is what a string takes in a slice, besides its bytes.
	stringHeader = 16
)

// size is what the item takes in memory. A body costs its capacity: the allocator rounds it up to a
// size class.
func size(key string, item Item) int64 {
	n := entryOverhead + len(key) + len(item.Location) + cap(item.Body)
	for _, tag := range item.Tags {
		n += len(tag) + stringHeader
	}
	return int64(n)
}

// Cache is safe for concurrent use.
type Cache struct {
	cfg Config

	mu    sync.Mutex
	items map[string]*list.Element // of *entry, most recently used first
	order *list.List
	bytes int64

	flights sync.Map // key -> *flight

	hits, staleHits, misses, purged, rebuilds, failures atomic.Int64
	// epoch counts the purge calls: a rebuild that sees it move while it ran may hold a stale page.
	epoch int64
}

// New returns an empty cache.
func New(cfg Config) *Cache {
	if cfg.MaxBytes <= 0 {
		cfg.MaxBytes = 48 << 20
	}
	if cfg.SoftTTL <= 0 {
		cfg.SoftTTL = time.Minute
	}
	if cfg.HardTTL <= 0 {
		cfg.HardTTL = time.Hour
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Cache{cfg: cfg, items: map[string]*list.Element{}, order: list.New()}
}

// Get returns the item under key and whether it is fresh or stale. An item past its hard TTL is gone.
func (c *Cache) Get(key string) (Item, State) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		c.misses.Add(1)
		return Item{}, Miss
	}
	e := el.Value.(*entry)
	age := c.cfg.Now().Sub(e.stored)
	if age >= c.cfg.HardTTL {
		c.remove(el)
		c.misses.Add(1)
		return Item{}, Miss
	}
	c.order.MoveToFront(el)
	if age >= c.cfg.SoftTTL {
		c.staleHits.Add(1)
		return e.item, Stale
	}
	c.hits.Add(1)
	return e.item, Fresh
}

// Set stores an item. One larger than the cache is not stored.
func (c *Cache) Set(key string, item Item) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.set(key, item)
}

// setUnlessPurged stores the item only if no purge ran since epoch was read.
func (c *Cache) setUnlessPurged(key string, item Item, epoch int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.epoch == epoch {
		c.set(key, item)
	}
}

func (c *Cache) readEpoch() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.epoch
}

// set stores an item; the caller holds the lock.
func (c *Cache) set(key string, item Item) {
	n := size(key, item)
	if el, ok := c.items[key]; ok {
		c.remove(el)
	}
	if n > c.cfg.MaxBytes {
		return
	}
	e := &entry{key: key, item: item, stored: c.cfg.Now(), size: n}
	c.items[key] = c.order.PushFront(e)
	c.bytes += n
	for c.bytes > c.cfg.MaxBytes {
		c.remove(c.order.Back())
	}
}

// Remove drops the item under key, if any.
func (c *Cache) Remove(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		c.remove(el)
	}
}

// Purge removes every item tagged with any of the tags, whatever its age, and returns how many. It
// reads every item: purges follow writes, which are rare, and an index by tag would cost more memory
// than the pages' own tags (ADR 0058).
func (c *Cache) Purge(tags ...string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.epoch++
	n := 0
	tagged := func(tag string) bool { return slices.Contains(tags, tag) }
	for el := c.order.Front(); el != nil; {
		next := el.Next()
		if slices.ContainsFunc(el.Value.(*entry).item.Tags, tagged) {
			c.remove(el)
			n++
		}
		el = next
	}
	c.purged.Add(int64(n))
	return n
}

// remove drops an element; the caller holds the lock.
func (c *Cache) remove(el *list.Element) {
	e := el.Value.(*entry)
	c.order.Remove(el)
	delete(c.items, e.key)
	c.bytes -= e.size
}

// Stats returns the counters and the size.
func (c *Cache) Stats() Stats {
	c.mu.Lock()
	items, bytes := len(c.items), c.bytes
	c.mu.Unlock()
	return Stats{Hits: c.hits.Load(), StaleHits: c.staleHits.Load(), Misses: c.misses.Load(), Purged: c.purged.Load(),
		Rebuilds: c.rebuilds.Load(), RebuildFailures: c.failures.Load(), Items: items, Bytes: bytes}
}

// flight is one rebuild in progress; the requests that want the same key wait for it.
type flight struct {
	done chan struct{}
	item Item
	err  error
}

// Build runs rebuild for key once at a time: concurrent callers for the same key share its result, so
// a popular page is rendered by one request, not by all. A rebuild that succeeds is stored. A purge
// that lands while it runs is honoured: the result is stored only if no tag it carries was purged
// since it started.
func (c *Cache) Build(ctx context.Context, key string, rebuild func(context.Context) (Item, error)) (Item, error) {
	f := &flight{done: make(chan struct{})}
	if existing, loaded := c.flights.LoadOrStore(key, f); loaded {
		f = existing.(*flight)
		select {
		case <-f.done:
			return f.item, f.err
		case <-ctx.Done():
			return Item{}, ctx.Err()
		}
	}
	defer func() {
		c.flights.Delete(key)
		close(f.done)
	}()
	c.rebuilds.Add(1)
	before := c.readEpoch()
	f.item, f.err = rebuild(ctx)
	if f.err != nil {
		c.failures.Add(1)
		return Item{}, f.err
	}
	if f.item.Uncacheable {
		c.Remove(key) // the page is no longer what was stored under this key
	} else {
		c.setUnlessPurged(key, f.item, before)
	} // a page built while a purge ran may already be stale
	return f.item, nil
}

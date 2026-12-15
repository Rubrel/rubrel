package ratelimit

import (
	"context"
	"sync"
	"time"
)

// maxTracked bounds the memory a flood of source addresses can take.
const maxTracked = 10_000

// Memory is the store of one instance. It is safe for concurrent use.
type Memory struct {
	now func() time.Time

	mu      sync.Mutex
	buckets map[string]time.Time // key -> theoretical arrival time (GCRA)
	windows map[string]*window
	locks   map[string]*offender
}

type window struct {
	attempts int
	ends     time.Time
}

type offender struct {
	count, lockouts int
	last, until     time.Time
}

// NewMemory returns an empty store reading time from now (time.Now when nil).
func NewMemory(now func() time.Time) *Memory {
	if now == nil {
		now = time.Now
	}
	return &Memory{now: now, buckets: map[string]time.Time{}, windows: map[string]*window{}, locks: map[string]*offender{}}
}

// Bucket is the generic cell rate algorithm: one number per client, the time its bucket will be empty
// again, which Valkey keeps too.
func (m *Memory) Bucket(_ context.Context, key string, perMinute, burst int) (time.Duration, error) {
	interval := time.Minute / time.Duration(perMinute)
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	tat, ok := m.buckets[key]
	if !ok || tat.Before(now) {
		tat = now
	}
	next := tat.Add(interval)
	if allowedAt := next.Add(-time.Duration(burst) * interval); now.Before(allowedAt) {
		return allowedAt.Sub(now), nil
	}
	if !ok {
		makeRoom(m.buckets, func(t time.Time) bool { return t.Before(now) })
	}
	m.buckets[key] = next
	return 0, nil
}

func (m *Memory) Take(_ context.Context, key string, limit int, length time.Duration) (time.Duration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	w := m.windows[key]
	if w == nil || !now.Before(w.ends) {
		makeRoom(m.windows, func(w *window) bool { return !now.Before(w.ends) })
		w = &window{ends: now.Add(length)}
		m.windows[key] = w
	}
	if w.attempts >= limit {
		return w.ends.Sub(now), nil
	}
	w.attempts++
	return 0, nil
}

func (m *Memory) GiveBack(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if w := m.windows[key]; w != nil && w.attempts > 0 {
		w.attempts--
	}
	return nil
}

func (m *Memory) LockedOut(_ context.Context, key string) (time.Duration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.locks[key]
	if !ok {
		return 0, nil
	}
	return max(o.until.Sub(m.now()), 0), nil
}

func (m *Memory) Fail(_ context.Context, key string, p Lockout) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	o := m.locks[key]
	if o == nil {
		makeRoom(m.locks, func(o *offender) bool { return now.Sub(o.last) > p.Max })
		o = &offender{}
		m.locks[key] = o
	}
	if quiet := now.Sub(o.last); quiet > p.Window {
		o.count = 0
	}
	if now.Sub(o.last) > p.Max {
		o.lockouts = 0
	}
	o.count++
	o.last = now
	if o.count >= p.Failures {
		o.until = now.Add(min(p.First<<min(o.lockouts, 10), p.Max))
		o.count = 0
		o.lockouts++
	}
	return nil
}

func (m *Memory) Ping(context.Context) error { return nil }

// makeRoom runs before a table takes a new client: when it is full it forgets what is over, and if it is
// still full, whatever is first. The memory stays bounded, at the price of one client starting again.
func makeRoom[V any](table map[string]V, over func(V) bool) {
	if len(table) < maxTracked {
		return
	}
	for key, v := range table {
		if over(v) {
			delete(table, key)
		}
	}
	for key := range table {
		if len(table) < maxTracked {
			return
		}
		delete(table, key)
	}
}

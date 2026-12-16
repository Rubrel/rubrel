package mcpserver

// Rate limits per address and per token, and the progressive lockout of addresses that present refused
// tokens (ADR 0013). They live in the process: several instances each count their own.

import (
	"net/netip"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Limits bounds what one client can ask. A zero field takes its default.
type Limits struct {
	// AddressPerMinute and AddressBurst bound the HTTP requests of one address, before any token is read.
	AddressPerMinute, AddressBurst int
	// CallsPerMinute and CallsBurst bound the tool calls of one token.
	CallsPerMinute, CallsBurst int
	// Failures refused tokens from one address within failureWindow lock it out.
	Failures int
}

func (l Limits) withDefaults() Limits {
	for _, d := range []struct {
		field *int
		value int
	}{
		{&l.AddressPerMinute, 300}, {&l.AddressBurst, 60},
		{&l.CallsPerMinute, 120}, {&l.CallsBurst, 30},
		{&l.Failures, 10},
	} {
		if *d.field <= 0 {
			*d.field = d.value
		}
	}
	return l
}

const (
	failureWindow = 15 * time.Minute
	firstLockout  = time.Minute
	maxLockout    = time.Hour
	// maxTracked bounds the memory a flood of addresses can take.
	maxTracked = 10_000
)

// table is a bounded map of per-client state.
type table[V any] map[string]*V

// of returns the state of key, making it if needed. A full table forgets one client: the memory stays
// bounded, at the price of that client starting again.
func (t table[V]) of(key string, fresh func() *V) *V {
	if v, ok := t[key]; ok {
		return v
	}
	if len(t) >= maxTracked {
		for old := range t {
			delete(t, old)
			break
		}
	}
	v := fresh()
	t[key] = v
	return v
}

type buckets struct {
	mu        sync.Mutex
	perSecond rate.Limit
	burst     int
	now       func() time.Time
	of        table[rate.Limiter]
}

func newBuckets(perMinute, burst int, now func() time.Time) *buckets {
	return &buckets{perSecond: rate.Limit(float64(perMinute) / 60), burst: burst, now: now, of: table[rate.Limiter]{}}
}

// take takes one unit for key; when none is left it returns how long until there is.
func (b *buckets) take(key string) time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	limiter := b.of.of(key, func() *rate.Limiter { return rate.NewLimiter(b.perSecond, b.burst) })
	now := b.now()
	reservation := limiter.ReserveN(now, 1)
	wait := reservation.DelayFrom(now)
	if wait > 0 {
		reservation.CancelAt(now)
	}
	return wait
}

type offender struct {
	count, lockouts int
	last, until     time.Time
}

type lockout struct {
	mu       sync.Mutex
	failures int
	now      func() time.Time
	of       table[offender]
}

// remaining returns how long key is still locked out.
func (l *lockout) remaining(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	o, ok := l.of[key]
	if !ok {
		return 0
	}
	return max(o.until.Sub(l.now()), 0)
}

// fail counts a refused token. Each lockout doubles the previous one; a quiet hour forgets them.
func (l *lockout) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	o := l.of.of(key, func() *offender { return &offender{} })
	if quiet := now.Sub(o.last); quiet > failureWindow {
		o.count = 0
		if quiet > maxLockout {
			o.lockouts = 0
		}
	}
	o.count++
	o.last = now
	if o.count >= l.failures {
		o.until = now.Add(min(firstLockout<<min(o.lockouts, 10), maxLockout))
		o.count = 0
		o.lockouts++
	}
}

// addressKey groups an IPv6 client's addresses: one /64 is one client.
func addressKey(a netip.Addr) string {
	if a.Is6() {
		if prefix, err := a.Prefix(64); err == nil {
			return prefix.String()
		}
	}
	return a.String()
}

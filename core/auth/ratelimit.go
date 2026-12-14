package auth

import (
	"net/netip"
	"sync"
	"time"
)

// Failed sign-ins are counted per client network (ADR 0046).
const (
	signInAttempts = 10
	signInWindow   = 15 * time.Minute
	// maxTracked bounds the memory a flood of source addresses can take.
	maxTracked = 10_000
)

// limiter counts attempts per client network in a fixed window. It lives in memory: the limit is per
// server instance until the shared store (Valkey, ADR 0018) is there.
type limiter struct {
	mu      sync.Mutex
	clients map[netip.Prefix]*window
}

type window struct {
	attempts int
	ends     time.Time
}

func newLimiter() *limiter { return &limiter{clients: map[netip.Prefix]*window{}} }

// network is what an attempt is counted against: an IPv4 address, or an IPv6 /64, which one client
// usually holds whole.
func network(from netip.Addr) netip.Prefix {
	bits := from.BitLen()
	if from.Is6() {
		bits = 64
	}
	p, _ := from.Prefix(bits) // the zero address gives the zero prefix, counted together
	return p
}

// take counts an attempt before it is checked, so that concurrent guesses cannot slip past. It returns
// how long to wait when the client has none left.
func (l *limiter) take(from netip.Addr, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := network(from)
	w := l.clients[key]
	if w == nil || !now.Before(w.ends) {
		l.makeRoom(now)
		w = &window{ends: now.Add(signInWindow)}
		l.clients[key] = w
	}
	if w.attempts >= signInAttempts {
		return w.ends.Sub(now)
	}
	w.attempts++
	return 0
}

// giveBack uncounts an attempt that succeeded: only failures use up the allowance.
func (l *limiter) giveBack(from netip.Addr) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if w := l.clients[network(from)]; w != nil && w.attempts > 0 {
		w.attempts--
	}
}

// makeRoom forgets ended windows, and if the table is still full, any one client.
func (l *limiter) makeRoom(now time.Time) {
	if len(l.clients) < maxTracked {
		return
	}
	for key, w := range l.clients {
		if !now.Before(w.ends) {
			delete(l.clients, key)
		}
	}
	for key := range l.clients {
		if len(l.clients) < maxTracked {
			return
		}
		delete(l.clients, key)
	}
}

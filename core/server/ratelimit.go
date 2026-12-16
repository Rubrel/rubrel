package server

import (
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/rubrel/rubrel/core/api/humaapi"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/render"
)

// RateLimiter limits how fast one client may use the public search (F-RECH-02, ADR 0076): a search costs
// the database more than a page from the cache, and anyone may ask. Clients are told apart by the
// address the connection comes from and nothing a request says about itself, since a header could be
// made up to get a bucket of one's own. Behind a reverse proxy that address is the proxy's: every visitor
// then shares one budget, so give it room or limit at the proxy.
type RateLimiter struct {
	rate  rate.Limit
	burst int
	// idle is how long a client unseen is remembered; max bounds how many are.
	idle time.Duration
	max  int
	now  func() time.Time

	mu      sync.Mutex
	clients map[netip.Prefix]*client
}

type client struct {
	limiter *rate.Limiter
	seen    time.Time
}

// NewRateLimiter allows each client perMinute requests a minute, with bursts of burst. Zero or less
// perMinute returns nil, which limits nothing.
func NewRateLimiter(perMinute, burst int) *RateLimiter {
	if perMinute <= 0 {
		return nil
	}
	return &RateLimiter{
		rate: rate.Limit(float64(perMinute) / 60), burst: max(burst, 1), idle: 10 * time.Minute, max: 10_000,
		now: time.Now, clients: map[netip.Prefix]*client{},
	}
}

// key is the address of a connection, an IPv6 one reduced to its /64: one subscriber holds billions of
// addresses of that size.
func key(remote string) netip.Prefix {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Prefix{}
	}
	addr = addr.Unmap()
	bits := addr.BitLen()
	if addr.Is6() {
		bits = 64
	}
	return netip.PrefixFrom(addr, bits).Masked()
}

// Allow reports whether the client may go on, or else how long it must wait.
func (l *RateLimiter) Allow(remote string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	k := key(remote)
	c, ok := l.clients[k]
	if !ok {
		l.forgetIdle(now)
		c = &client{limiter: rate.NewLimiter(l.rate, l.burst)}
		l.clients[k] = c
	}
	c.seen = now
	r := c.limiter.ReserveN(now, 1)
	if delay := r.DelayFrom(now); delay > 0 {
		r.CancelAt(now)
		return false, delay
	}
	return true, 0
}

// forgetIdle makes room for a new client: those unseen for a while go, and when the table is still full
// of active ones it starts again, which gives every client a fresh budget rather than refusing the
// newcomer. An attacker with that many addresses has no use for limits.
func (l *RateLimiter) forgetIdle(now time.Time) {
	if len(l.clients) < l.max {
		return
	}
	for k, c := range l.clients {
		if now.Sub(c.seen) > l.idle {
			delete(l.clients, k)
		}
	}
	if len(l.clients) >= l.max {
		clear(l.clients)
	}
}

// limits reports whether a request is one the limiter is for: a search, by the API or by the page.
func limits(r *http.Request) bool {
	return (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
		(r.URL.Path == humaapi.Prefix+"/search" || r.URL.Path == render.SearchPath)
}

// withRateLimit answers 429, with the time to wait, to a client that searches too often.
func withRateLimit(next http.Handler, l *RateLimiter) http.Handler {
	if l == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if limits(r) {
			if ok, wait := l.Allow(r.RemoteAddr); !ok {
				w.Header().Set("Retry-After", strconv.Itoa(int(wait/time.Second)+1))
				writeProblem(w, r, problem.New(problem.RateLimited, "Too many searches: try again in a moment."))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

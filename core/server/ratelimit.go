package server

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/rubrel/rubrel/core/api/humaapi"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/ratelimit"
	"github.com/rubrel/rubrel/core/render"
)

// RateLimiter limits how fast one client may use the public search (F-RECH-02, ADR 0076): a search costs
// the database more than a page from the cache, and anyone may ask. Clients are told apart by the
// address the connection comes from and nothing a request says about itself, since a header could be
// made up to get a bucket of one's own. Behind a reverse proxy that address is the proxy's unless the
// proxy is trusted (RUBREL_TRUSTED_PROXIES, TrustedProxies): the client is then the one it forwarded.
// Instances that share a store (Valkey, ADR 0083) share the budget.
type RateLimiter struct {
	perMinute, burst int
	store            ratelimit.Store
}

// NewRateLimiter allows each client perMinute requests a minute, with bursts of burst, counted in store
// (the memory of the instance when nil). Zero or less perMinute returns nil, which limits nothing.
func NewRateLimiter(perMinute, burst int, store ratelimit.Store) *RateLimiter {
	if perMinute <= 0 {
		return nil
	}
	if store == nil {
		store = ratelimit.NewMemory(nil)
	}
	return &RateLimiter{perMinute: perMinute, burst: max(burst, 1), store: store}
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

// Allow reports whether the client may go on, or else how long it must wait. A store that cannot answer
// lets the request through: Fallback is what keeps a store that is down from being one.
func (l *RateLimiter) Allow(ctx context.Context, remote string) (bool, time.Duration) {
	wait, _ := l.store.Bucket(ctx, "search:"+key(remote).String(), l.perMinute, l.burst)
	return wait == 0, wait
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
			if ok, wait := l.Allow(r.Context(), r.RemoteAddr); !ok {
				w.Header().Set("Retry-After", strconv.Itoa(int(wait/time.Second)+1))
				writeProblem(w, r, problem.New(problem.RateLimited, "Too many searches: try again in a moment."))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

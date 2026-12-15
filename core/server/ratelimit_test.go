package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Spec: F-RECH-02, ADR 0076: a client that searches too often is told to wait, by address and nothing
// else.

func TestRateLimiterAllowsBurstsThenMakesClientsWait(t *testing.T) {
	l := NewRateLimiter(60, 3) // one a second, three at once
	clock := time.Now()
	l.now = func() time.Time { return clock }
	for i := range 3 {
		if ok, _ := l.Allow("192.0.2.1:1000"); !ok {
			t.Fatalf("request %d of the burst was refused", i+1)
		}
	}
	ok, wait := l.Allow("192.0.2.1:2000") // another port, the same client
	if ok || wait <= 0 || wait > time.Second {
		t.Fatalf("the fourth request = %v, wait %v; want a refusal that says to wait under a second", ok, wait)
	}
	if ok, _ := l.Allow("192.0.2.2:1000"); !ok {
		t.Fatal("another client shares the first one's budget")
	}
	clock = clock.Add(1100 * time.Millisecond)
	if ok, _ := l.Allow("192.0.2.1:1000"); !ok {
		t.Fatal("the client is still refused after the wait")
	}
	// A refused request costs nothing: asking again at once does not push the wait further.
	l.Allow("192.0.2.1:1000")
	_, first := l.Allow("192.0.2.1:1000")
	_, second := l.Allow("192.0.2.1:1000")
	if first != second {
		t.Fatalf("waits %v then %v: refused requests are charged", first, second)
	}
}

func TestRateLimiterTellsClientsByAddressOnly(t *testing.T) {
	for _, c := range []struct{ a, b string }{
		{"[2001:db8:1:2::1]:80", "[2001:db8:1:2:ffff::9]:99"}, // one /64
		{"[::ffff:192.0.2.7]:80", "192.0.2.7:81"},             // the same IPv4 address, written another way
		{"192.0.2.7", "192.0.2.7:80"},                         // no port
	} {
		if key(c.a) != key(c.b) {
			t.Errorf("%s and %s are different clients", c.a, c.b)
		}
	}
	if key("[2001:db8:1:2::1]:80") == key("[2001:db8:1:3::1]:80") {
		t.Error("two /64 networks are one client")
	}
	if key("nonsense").IsValid() {
		t.Error("an address that is none has a bucket of its own")
	}
	if NewRateLimiter(0, 5) != nil || NewRateLimiter(-1, 5) != nil {
		t.Error("no rate means no limiter")
	}
}

func TestRateLimiterIsBounded(t *testing.T) {
	l := NewRateLimiter(60, 1)
	l.max = 3
	clock := time.Now()
	l.now = func() time.Time { return clock }
	for _, addr := range []string{"192.0.2.1", "192.0.2.2", "192.0.2.3"} {
		l.Allow(addr)
	}
	clock = clock.Add(l.idle + time.Second)
	l.Allow("192.0.2.4") // the idle ones go
	if len(l.clients) != 1 {
		t.Fatalf("%d clients after the idle ones went", len(l.clients))
	}
	for _, addr := range []string{"192.0.2.5", "192.0.2.6", "192.0.2.7"} {
		l.Allow(addr)
	}
	if len(l.clients) > 3 {
		t.Fatalf("%d clients, want at most 3", len(l.clients))
	}
}

func TestOnlySearchesAreLimited(t *testing.T) {
	served := 0
	h := withRateLimit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { served++ }), NewRateLimiter(60, 1))
	do := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, nil)
		r.RemoteAddr = "192.0.2.1:1"
		h.ServeHTTP(rec, r)
		return rec
	}
	for range 5 {
		do(http.MethodGet, "/blog/post")
		do(http.MethodPost, "/api/v1/search")
	}
	if served != 10 {
		t.Fatalf("%d requests that are not searches were served, want 10", served)
	}
	do(http.MethodGet, "/search?q=a")
	rec := do(http.MethodGet, "/api/v1/search?q=a")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("the second search: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	if served != 11 {
		t.Fatalf("served %d", served)
	}
	// Without a limiter nothing is wrapped.
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	if withRateLimit(next, nil) == nil {
		t.Fatal("no handler")
	}
}

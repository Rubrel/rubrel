package server

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

// Spec: F-RECH-02, ADR 0083: behind a reverse proxy the client is told apart by the address the proxy
// saw, and by nothing a client says about itself.

func clientSeen(t *testing.T, proxies, peer string, forwarded ...string) string {
	t.Helper()
	trusted, err := ParseTrustedProxies(proxies)
	if err != nil {
		t.Fatal(err)
	}
	var got string
	h := behindProxies(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.RemoteAddr }), trusted)
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = peer
	for _, f := range forwarded {
		r.Header.Add("X-Forwarded-For", f)
	}
	h.ServeHTTP(httptest.NewRecorder(), r)
	return got
}

func TestForwardedClient(t *testing.T) {
	for _, c := range []struct {
		name, proxies, peer, want string
		forwarded                 []string
	}{
		{"one proxy", "10.0.0.1", "10.0.0.1:5000", "203.0.113.9:0", []string{"203.0.113.9"}},
		{"a chain of trusted proxies", "10.0.0.0/8", "10.0.0.1:5000", "203.0.113.9:0", []string{"203.0.113.9, 10.0.0.7"}},
		{"what the client wrote is not read", "10.0.0.1", "10.0.0.1:5000", "203.0.113.9:0", []string{"1.2.3.4, 203.0.113.9"}},
		{"the proxy's own lines count too", "10.0.0.0/8", "10.0.0.1:5000", "203.0.113.9:0", []string{"1.1.1.1, 203.0.113.9", "10.0.0.2"}},
		{"a connection that is not a proxy is never believed", "10.0.0.1", "198.51.100.4:5000", "198.51.100.4:5000", []string{"1.2.3.4"}},
		{"no header", "10.0.0.1", "10.0.0.1:5000", "10.0.0.1:5000", nil},
		{"garbage keeps the connection", "10.0.0.1", "10.0.0.1:5000", "10.0.0.1:5000", []string{"1.2.3.4, nonsense"}},
		{"an empty entry keeps the connection", "10.0.0.1", "10.0.0.1:5000", "10.0.0.1:5000", []string{"1.2.3.4,"}},
		{"every hop trusted gives the first", "10.0.0.0/8", "10.0.0.1:5000", "10.0.0.9:0", []string{"10.0.0.9, 10.0.0.2"}},
		{"ports and brackets", "10.0.0.1", "10.0.0.1:5000", "[2001:db8::1]:0", []string{"[2001:db8::1]:443"}},
		{"bare IPv6", "10.0.0.1", "10.0.0.1:5000", "[2001:db8::1]:0", []string{"2001:db8::1"}},
		{"IPv4 in IPv6", "10.0.0.1", "[::ffff:10.0.0.1]:5000", "203.0.113.9:0", []string{"::ffff:203.0.113.9"}},
		{"a zone is refused", "10.0.0.1", "10.0.0.1:5000", "10.0.0.1:5000", []string{"fe80::1%eth0"}},
		{"nothing trusted", "", "10.0.0.1:5000", "10.0.0.1:5000", []string{"1.2.3.4"}},
		{"a peer with no port is not a connection", "10.0.0.1", "10.0.0.1", "10.0.0.1", []string{"1.2.3.4"}},
	} {
		if got := clientSeen(t, c.proxies, c.peer, c.forwarded...); got != c.want {
			t.Errorf("%s: client %q, want %q", c.name, got, c.want)
		}
	}
}

func TestParseTrustedProxies(t *testing.T) {
	got, err := ParseTrustedProxies(" 10.0.0.0/8 , 192.0.2.7,2001:db8::/32,::ffff:198.51.100.0/120,")
	if err != nil || len(got) != 4 {
		t.Fatalf("parsed %v, %v", got, err)
	}
	for _, in := range []string{"10.1.2.3", "192.0.2.7", "2001:db8::5", "198.51.100.9"} {
		if !got.contains(mustAddr(t, in)) {
			t.Errorf("%s is not trusted", in)
		}
	}
	if got.contains(mustAddr(t, "192.0.2.8")) {
		t.Error("a single address trusts its neighbour")
	}
	for _, bad := range []string{"private", "10.0.0.0/33", "1.2.3"} {
		if _, err := ParseTrustedProxies(bad); err == nil {
			t.Errorf("%q is accepted", bad)
		}
	}
}

func mustAddr(t *testing.T, s string) netip.Addr {
	t.Helper()
	a, err := netip.ParseAddr(s)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

package outbound

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Spec: ADR 0083: the container health check reaches the server on loopback, and nothing else.
func TestProbe(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			_, _ = w.Write([]byte("ok"))
		case "/redirect":
			http.Redirect(w, r, "http://169.254.169.254/", http.StatusFound)
		default:
			http.Error(w, "no", http.StatusServiceUnavailable)
		}
	}))
	t.Cleanup(server.Close)
	addr := strings.TrimPrefix(server.URL, "http://")
	if err := Probe(t.Context(), addr, "/health"); err != nil {
		t.Fatalf("Probe() = %v", err)
	}
	_, port, _ := net.SplitHostPort(addr)
	if err := Probe(t.Context(), "0.0.0.0:"+port, "/health"); err != nil {
		t.Errorf("a wildcard address is reached through loopback: %v", err)
	}
	if err := Probe(t.Context(), ":"+port, "/health"); err != nil {
		t.Errorf("no host: %v", err)
	}
	for _, c := range []struct{ addr, path string }{{addr, "/ready"}, {addr, "/redirect"}} {
		if err := Probe(t.Context(), c.addr, c.path); err == nil {
			t.Errorf("Probe(%s) = nil", c.path)
		}
	}
	for _, bad := range []string{"8080", "example.com:80", "192.0.2.1:80", "10.0.0.1:80", "[2001:db8::1]:80"} {
		if err := Probe(t.Context(), bad, "/health"); err == nil {
			t.Errorf("Probe(%q) reached %s", bad, bad)
		}
	}
	if _, err := loopback("[::]:80"); err != nil {
		t.Errorf("an IPv6 wildcard: %v", err)
	}
	if err := Probe(t.Context(), addr, "bad path"); err == nil {
		t.Error("a bad path is accepted")
	}
	if err := Probe(t.Context(), "127.0.0.1:1", "/health"); err == nil {
		t.Error("nobody listens")
	}
}

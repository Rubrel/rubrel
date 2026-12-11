package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
)

// whoami answers with the authenticated user, or "anonymous".
var whoami = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	if p, ok := PrincipalFrom(r.Context()); ok {
		_, _ = w.Write([]byte(p.UserID()))
		return
	}
	_, _ = w.Write([]byte("anonymous"))
})

func serve(h http.Handler, authorization string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/collections", nil)
	r.RemoteAddr = "192.0.2.10:4242"
	r = r.WithContext(audit.WithRequestID(r.Context(), "req-9"))
	if authorization != "" {
		r.Header.Set("Authorization", authorization)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// ADR 0013 and ADR 0011: a bearer token authenticates the request; an invalid one stops it with a 401
// Problem Details response that says nothing about why.
func TestAuthenticatorMiddleware(t *testing.T) {
	f := newFixture(t)
	_, s := f.create(t, NewToken{Kind: Personal})
	h := Authenticator{Tokens: f.svc}.Wrap(whoami)

	cases := []struct {
		name, header string
		status       int
		body         string
	}{
		{"anonymous", "", http.StatusOK, "anonymous"},
		{"valid", "Bearer " + s.Reveal(), http.StatusOK, "admin"},
		{"scheme is case-insensitive", "bearer " + s.Reveal(), http.StatusOK, "admin"},
		{"unknown", "Bearer " + newSecret(Personal).Reveal(), http.StatusUnauthorized, ""},
		{"other scheme", "Basic not-checked", http.StatusUnauthorized, ""},
	}
	for _, c := range cases {
		w := serve(h, c.header)
		if w.Code != c.status || (c.body != "" && w.Body.String() != c.body) {
			t.Errorf("%s: %d %q, want %d %q", c.name, w.Code, w.Body.String(), c.status, c.body)
			continue
		}
		if c.status != http.StatusUnauthorized {
			continue
		}
		var p problem
		if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || p.Code != "invalid_token" || p.Status != 401 || p.RequestID != "req-9" {
			t.Errorf("%s: problem = %+v, %v", c.name, p, err)
		}
		if w.Header().Get("Content-Type") != "application/problem+json" || w.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("%s: headers = %v", c.name, w.Header())
		}
	}
	if seen := f.store.seen[netip.MustParseAddr("192.0.2.10")]; !seen {
		t.Error("the client address was not taken from RemoteAddr")
	}
}

func TestAuthenticatorHooks(t *testing.T) {
	f := newFixture(t)
	_, s := f.create(t, NewToken{Kind: Personal})
	var got error
	proxy := netip.MustParseAddr("203.0.113.7")
	h := Authenticator{
		Tokens:     f.svc,
		ClientAddr: func(*http.Request) netip.Addr { return proxy },
		OnError:    func(w http.ResponseWriter, _ *http.Request, err error) { got = err; w.WriteHeader(http.StatusTeapot) },
	}.Wrap(whoami)
	if w := serve(h, "Bearer "+s.Reveal()); w.Code != http.StatusOK || !f.store.seen[proxy] {
		t.Fatalf("custom ClientAddr not used: %d", w.Code)
	}
	f.store.fail = errors.New("down")
	if w := serve(h, "Bearer "+s.Reveal()); w.Code != http.StatusTeapot || got == nil || errors.Is(got, ErrInvalidToken) {
		t.Fatalf("custom OnError: %d, %v", w.Code, got)
	}
	// The default hides store failures behind a 500 with no detail.
	w := serve(Authenticator{Tokens: f.svc}.Wrap(whoami), "Bearer "+s.Reveal())
	if w.Code != http.StatusInternalServerError || w.Header().Get("WWW-Authenticate") != "" {
		t.Fatalf("store failure: %d %v", w.Code, w.Header())
	}
}

func TestRemoteAddr(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	for addr, want := range map[string]string{"[::ffff:192.0.2.1]:80": "192.0.2.1", "[2001:db8::1]:443": "2001:db8::1", "pipe": "invalid IP"} {
		r.RemoteAddr = addr
		if got := RemoteAddr(r).String(); got != want {
			t.Errorf("RemoteAddr(%q) = %s, want %s", addr, got, want)
		}
	}
}

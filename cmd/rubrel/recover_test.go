package main

import (
	"bytes"
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/auth/sso"
	"github.com/rubrel/rubrel/core/auth/totp"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/ratelimit"
	"github.com/rubrel/rubrel/core/server"
)

// ADR 0052: a technical administrator who lost their token gets a new one on the server, and only they
// do; the server wires the account routes.
func TestRecoverCommand(t *testing.T) {
	ctx := t.Context()
	vars := map[string]string{databaseURLEnv: testDatabaseURL(t)}
	if err := run(ctx, []string{"admin", "ada@example.com"}, env(vars), io.Discard); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{"no email": {"recover"}, "unknown email": {"recover", "x@example.com"}} {
		if err := run(ctx, args, env(vars), io.Discard); err == nil {
			t.Errorf("%s: recover succeeded", name)
		}
	}
	if err := run(ctx, []string{"recover", "ada@example.com"}, env(nil), io.Discard); err == nil {
		t.Error("recover without a database succeeded")
	}
	var out bytes.Buffer
	if err := run(ctx, []string{"recover", "ADA@example.com"}, env(vars), &out); err != nil {
		t.Fatalf("recover = %v", err)
	}

	db, err := openDatabase(ctx, env(vars))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cfg := serverConfig(db, "test-cursor-key", false)
	if err := attachSessions(&cfg, db, env(map[string]string{webauthnOriginEnv: "http://example.org"}), ratelimit.NewMemory(nil)); err == nil {
		t.Fatal("passkeys over plain http")
	}
	provider := map[string]string{sso.IssuerEnv: "https://id.example.test", sso.ClientIDEnv: "rubrel"}
	if err := attachSessions(&cfg, db, env(provider), ratelimit.NewMemory(nil)); err == nil {
		t.Fatal("a sign-in provider without the address of the admin")
	}
	provider[siteURLEnv] = "https://cms.example.test"
	if err := attachSessions(&cfg, db, env(provider), ratelimit.NewMemory(nil)); err != nil {
		t.Fatalf("a sign-in provider that is not asked yet = %v", err)
	}
	provider[outbound.PortsEnv] = "http"
	if err := attachSessions(&cfg, db, env(provider), ratelimit.NewMemory(nil)); err == nil {
		t.Fatal("a wrong policy of outgoing requests")
	}
	if err := attachSessions(&cfg, db, env(map[string]string{webauthnOriginEnv: "http://localhost:8104"}), ratelimit.NewMemory(nil)); err != nil {
		t.Fatal(err)
	}
	h := server.Handler(cfg)
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/admin/users", nil)
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(out.String()))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("account routes with a bearer token = %d, want 403", rec.Code)
	}
}

// F-USR-02, ADR 0096: with a key, `rubrel serve` asks a new administrator for a second factor before
// anything else. One who lost it gets back in with `rubrel recover`, which removes what would bar the way.
func TestTheSecondFactorIsWired(t *testing.T) {
	ctx := t.Context()
	vars := map[string]string{databaseURLEnv: testDatabaseURL(t), totp.KeyEnv: rand.Text() + rand.Text(), siteURLEnv: "https://cms.example.test"}
	db, err := openDatabase(ctx, env(vars))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	cfg, closeSite, err := assemble(ctx, env(vars), db, "key", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeSite)
	site := httptest.NewServer(server.Handler(cfg))
	t.Cleanup(site.Close)
	var out bytes.Buffer
	if err := run(ctx, []string{"admin", "ada@example.com"}, env(vars), &out); err != nil {
		t.Fatal(err)
	}
	p := &person{t: t, url: site.URL, token: strings.TrimSpace(out.String())}
	p.signInWithoutTheme()
	p.admin(http.MethodGet, "/admin/users", "", http.StatusForbidden)
	made := p.admin(http.MethodPost, "/admin/second-factor", "{}", http.StatusOK)
	if uri, _ := made["uri"].(string); !strings.HasPrefix(uri, "otpauth://totp/cms.example.test:ada@example.com?") {
		t.Fatalf("uri = %q", made["uri"])
	}
	// Put in use as the first code would.
	if _, err := db.Exec(ctx, `UPDATE totp_factors SET secret = pending, confirmed_at = now(), pending = NULL, pending_until = NULL`); err != nil {
		t.Fatal(err)
	}
	p.admin(http.MethodGet, "/admin/me", "", http.StatusUnauthorized)
	if _, view, _ := p.send(http.MethodPost, "/api/v1/session", `{"token": "`+p.token+`"}`, nil); view["challenge"] == nil {
		t.Fatalf("sign in = %v, want a challenge", view)
	}

	out.Reset()
	if err := run(ctx, []string{"recover", "ada@example.com"}, env(vars), &out); err != nil {
		t.Fatal(err)
	}
	p.token = strings.TrimSpace(out.String())
	p.signInWithoutTheme()
	p.admin(http.MethodGet, "/admin/me", "", http.StatusOK)

	vars[totp.KeyEnv] = "short"
	if err := attachSessions(&cfg, db, env(vars), ratelimit.NewMemory(nil)); err == nil {
		t.Error("a key that is too short was accepted")
	}
	if err := checkConfig(env(vars)); err == nil || !strings.Contains(err.Error(), totp.KeyEnv) {
		t.Errorf("rubrel check = %v", err)
	}
}

// ADR 0096: an authenticator app names the site by the host people sign in at.
func TestIssuer(t *testing.T) {
	for want, vars := range map[string]map[string]string{
		"Rubrel":           {},
		"www.example.test": {siteURLEnv: "https://www.example.test"},
		"cms.example.test": {siteURLEnv: "https://www.example.test", webauthnOriginEnv: "https://cms.example.test:8443"},
	} {
		if got := issuer(env(vars)); got != want {
			t.Errorf("issuer = %q, want %q", got, want)
		}
	}
}

package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"net/url"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/server"
)

func env(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

func TestOpenAPICommand(t *testing.T) {
	var out bytes.Buffer
	if err := run(t.Context(), []string{"openapi"}, env(nil), &out); err != nil || !strings.Contains(out.String(), `"openapi": "3.1.0"`) {
		t.Fatalf("rubrel openapi = %v, %.80s", err, out.String())
	}
	if err := run(t.Context(), []string{"nope"}, env(nil), &out); err == nil {
		t.Fatal("unknown command = nil, want an error")
	}
}

// Tokens by default (ADR 0013): the API is open without authentication only on explicit request, and
// only on a loopback address.
func TestOpenAccessOnlyOnLoopbackAndOnRequest(t *testing.T) {
	if open, err := openAccess("", "0.0.0.0:80"); err != nil || open {
		t.Fatalf("default = %v, %v; want tokens", open, err)
	}
	for _, addr := range []string{"127.0.0.1:8080", "[::1]:8080", "localhost:8080"} {
		if open, err := openAccess("allow", addr); err != nil || !open {
			t.Fatalf("allow on %s = %v, %v; want open", addr, open, err)
		}
	}
	for _, addr := range []string{":8080", "0.0.0.0:8080", "192.168.1.2:80", "example.com:80", "nonsense"} {
		if _, err := openAccess("allow", addr); err == nil {
			t.Errorf("allow on %s = nil error, want a refusal", addr)
		}
	}
	if _, err := openAccess("yes", "127.0.0.1:8080"); err == nil {
		t.Error("an unknown value = nil error, want a refusal")
	}
}

// testDatabaseURL is the test database URL pointing at a schema of the test's own (databasetest), so
// the commands, which connect by URL, never touch another test's tables.
func testDatabaseURL(t *testing.T) string {
	t.Helper()
	db := databasetest.Open(t)
	var schema string
	if err := db.QueryRow(t.Context(), `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(os.Getenv(databasetest.URLEnv))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema+",public") // public holds the extensions (databasetest)
	u.RawQuery = q.Encode()
	return u.String()
}

func TestServeNeedsAWorkingConfiguration(t *testing.T) {
	ctx := t.Context()
	cases := map[string]map[string]string{
		"open on a public address": {unauthenticatedEnv: "allow", addrEnv: "0.0.0.0:0"},
		"no database":              {},
		"bad database URL":         {databaseURLEnv: "postgres://%zz"},
	}
	for name, vars := range cases {
		if err := run(ctx, nil, env(vars), nil); err == nil {
			t.Errorf("%s: run() = nil, want an error", name)
		}
	}
}

func TestServeRunsUntilTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	vars := map[string]string{databaseURLEnv: testDatabaseURL(t), addrEnv: "127.0.0.1:0"}
	if err := run(ctx, []string{"serve"}, env(vars), nil); err != nil {
		t.Fatalf("serve = %v, want nil after the context ends", err)
	}
	vars[addrEnv] = "127.0.0.1:-1"
	if err := run(t.Context(), nil, env(vars), nil); err == nil {
		t.Fatal("serve on an invalid address = nil, want an error")
	}
}

// The first administrator's token opens the API; without a token or with a wrong one, it answers 401
// (ADR 0013, F-USR-01).
func TestAdminCommandPrintsATokenThatOpensTheAPI(t *testing.T) {
	ctx := t.Context()
	dbURL := testDatabaseURL(t)
	vars := map[string]string{databaseURLEnv: dbURL}
	if err := run(ctx, []string{"admin"}, env(vars), io.Discard); err == nil {
		t.Fatal("admin without an email = nil, want a usage error")
	}
	if err := run(ctx, []string{"admin", "admin@example.com"}, env(nil), io.Discard); err == nil {
		t.Fatal("admin without a database = nil, want an error")
	}
	var out bytes.Buffer
	if err := run(ctx, []string{"admin", "admin@example.com", "Ada"}, env(vars), &out); err != nil {
		t.Fatalf("rubrel admin = %v", err)
	}
	token := strings.TrimSpace(out.String())
	if err := run(ctx, []string{"admin", "admin@example.com"}, env(vars), io.Discard); err == nil {
		t.Fatal("a second admin with the same email = nil, want an error")
	}

	db, err := openDatabase(ctx, env(vars))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	h := server.Handler(serverConfig(db, "test-cursor-key", false))
	status := func(authorization string) int {
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/collections", nil)
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := status("Bearer " + token); got != http.StatusOK {
		t.Errorf("with the admin token: %d, want 200", got)
	}
	if got := status(""); got != http.StatusUnauthorized {
		t.Errorf("without a token: %d, want 401", got)
	}
	if got := status("Bearer rbl_pat_" + strings.Repeat("a", 52)); got != http.StatusUnauthorized {
		t.Errorf("with an unknown token: %d, want 401", got)
	}
}

// Open for local development: no authentication, every permission.
func TestServerConfigOpen(t *testing.T) {
	db := databasetest.Open(t)
	cfg := serverConfig(db, "", true)
	if cfg.Authenticate != nil || cfg.Authorizer != (api.AllowAll{}) {
		t.Fatalf("open config = %+v, want AllowAll without authentication", cfg)
	}
}

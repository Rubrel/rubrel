package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
	if err := attachSessions(&cfg, db, "http://example.org", ratelimit.NewMemory(nil)); err == nil {
		t.Fatal("passkeys over plain http")
	}
	if err := attachSessions(&cfg, db, "http://localhost:8104", ratelimit.NewMemory(nil)); err != nil {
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

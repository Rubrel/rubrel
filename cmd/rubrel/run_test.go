package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/content/postgres"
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

// Deny by default (ADR 0013): the API is open without authentication only on explicit request, and
// only on a loopback address.
func TestAuthorizerIsDenyAllUnlessOpenedOnLoopback(t *testing.T) {
	if a, err := authorizer("", "0.0.0.0:80"); err != nil || a != (api.DenyAll{}) {
		t.Fatalf("default = %v, %v; want DenyAll", a, err)
	}
	for _, addr := range []string{"127.0.0.1:8080", "[::1]:8080", "localhost:8080"} {
		if a, err := authorizer("allow", addr); err != nil || a != (api.AllowAll{}) {
			t.Fatalf("allow on %s = %v, %v; want AllowAll", addr, a, err)
		}
	}
	for _, addr := range []string{":8080", "0.0.0.0:8080", "192.168.1.2:80", "example.com:80", "nonsense"} {
		if _, err := authorizer("allow", addr); err == nil {
			t.Errorf("allow on %s = nil error, want a refusal", addr)
		}
	}
	if _, err := authorizer("yes", "127.0.0.1:8080"); err == nil {
		t.Error("an unknown value = nil error, want a refusal")
	}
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
	postgres.OpenTestDatabase(t) // waits for the database and resets it
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	vars := map[string]string{databaseURLEnv: os.Getenv(postgres.TestDatabaseURLEnv), addrEnv: "127.0.0.1:0"}
	if err := run(ctx, []string{"serve"}, env(vars), nil); err != nil {
		t.Fatalf("serve = %v, want nil after the context ends", err)
	}
	vars[addrEnv] = "127.0.0.1:-1"
	if err := run(t.Context(), nil, env(vars), nil); err == nil {
		t.Fatal("serve on an invalid address = nil, want an error")
	}
}

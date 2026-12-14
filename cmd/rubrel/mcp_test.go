package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/mcpserver"
	"github.com/rubrel/rubrel/core/server"
)

// F-IA-03, ADR-0045: MCP is served only when asked for, only with API tokens.
func TestMCPConfiguration(t *testing.T) {
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	status := func(vars map[string]string) int {
		t.Helper()
		cfg, closeSite, err := assemble(t.Context(), env(vars), db, "key", false)
		if err != nil {
			t.Fatal(err)
		}
		defer closeSite()
		rec := httptest.NewRecorder()
		server.Handler(cfg).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, mcpserver.Path, nil))
		return rec.Code
	}
	if got := status(nil); got != http.StatusNotFound {
		t.Errorf("off by default: %d, want 404", got)
	}
	if got := status(map[string]string{mcpEnv: "on"}); got != http.StatusUnauthorized {
		t.Errorf("on, without a token: %d, want 401", got)
	}
	// With a theme, /mcp is ahead of its pages and the tools use its blocks.
	if got := status(map[string]string{mcpEnv: "on", themeDirEnv: "../../themes/demo", engineEnv: "templ"}); got != http.StatusUnauthorized {
		t.Errorf("with a theme: %d, want 401", got)
	}
	for name, c := range map[string]struct {
		vars map[string]string
		open bool
	}{
		"an unknown value": {map[string]string{mcpEnv: "yes"}, false},
		"the open API":     {map[string]string{mcpEnv: "on"}, true},
	} {
		if _, _, err := assemble(t.Context(), env(c.vars), db, "key", c.open); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if got := splitOrigins(" https://a.example, ,https://b.example"); !slices.Equal(got, []string{"https://a.example", "https://b.example"}) {
		t.Errorf("origins = %v", got)
	}
}

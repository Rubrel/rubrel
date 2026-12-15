package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/server"
)

// F-AIDE-01, F-AIDE-02, ADR 0079: on the assembled server, the help of a field comes from the schema,
// the site administrator writes over it and gets the shipped text back by resetting, the tour is
// remembered, and a token cannot reach any of it.
func TestTheHelpIsServedAndOverridden(t *testing.T) {
	databaseURL := testDatabaseURL(t)
	db, err := postgres.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	cfg, closeSite, err := assemble(t.Context(), env(nil), db, "key", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeSite)
	site := httptest.NewServer(server.Handler(cfg))
	t.Cleanup(site.Close)
	var printed bytes.Buffer
	if err := createAdmin(t.Context(), []string{"help@example.com"}, env(map[string]string{databaseURLEnv: databaseURL}), &printed); err != nil {
		t.Fatal(err)
	}
	p := &person{t: t, url: site.URL, token: strings.TrimSpace(printed.String())}
	p.signInWithoutTheme()
	p.admin(http.MethodPost, "/collections", `{"handle": "articles", "name": "Articles", "schema": {"type": "object",
		"properties": {"title": {"type": "string", "description": "What readers see first."}}}}`, http.StatusCreated)

	entries := func(locale string) map[string]any {
		return p.admin(http.MethodGet, "/admin/help?locale="+locale, "", http.StatusOK)["entries"].(map[string]any)
	}
	hint := func(locale string) any {
		return entries(locale)["field.articles.title"].(map[string]any)["hint"]
	}
	if hint("en") != "What readers see first." || entries("en")["screen.entries"] == nil || entries("en")["action.entry.publish"] == nil {
		t.Fatalf("the served help = %v", entries("en"))
	}
	const field = "/admin/help/entries/field.articles.title"
	p.admin(http.MethodPut, field, `{"hint": "The headline of the article."}`, http.StatusNoContent)
	if hint("en") != "The headline of the article." {
		t.Errorf("hint = %v", hint("en"))
	}
	if hint("fr") != "What readers see first." {
		t.Errorf("another locale sees the English override: %v", hint("fr"))
	}
	p.admin(http.MethodPut, "/admin/help/entries/field.articles.nothing", `{"hint": "x"}`, http.StatusNotFound)
	p.admin(http.MethodPut, field, `{"hint": "<b>"}`, http.StatusUnprocessableEntity)
	rows := p.admin(http.MethodGet, "/admin/help/entries", "", http.StatusOK)["entries"].([]any)
	if len(rows) < 20 {
		t.Errorf("%d rows", len(rows))
	}
	p.admin(http.MethodDelete, field, "", http.StatusNoContent)
	if hint("en") != "What readers see first." {
		t.Errorf("hint after reset = %v", hint("en"))
	}
	p.admin(http.MethodDelete, field, "", http.StatusNotFound)

	p.admin(http.MethodPut, "/admin/help/tours/first-article", "", http.StatusNoContent)
	if seen := p.admin(http.MethodGet, "/admin/help", "", http.StatusOK)["seen"].([]any); len(seen) != 1 || seen[0] != "tour.first-article" {
		t.Errorf("seen = %v", seen)
	}
	p.admin(http.MethodDelete, "/admin/help/tours/first-article", "", http.StatusNoContent)
	p.admin(http.MethodPut, "/admin/help/tours/nothing", "", http.StatusNotFound)
	if view := p.admin(http.MethodGet, "/session", "", http.StatusOK); view["permissions"].(map[string]any)["manage_help"] != true {
		t.Errorf("the session does not offer the help screen: %v", view)
	}

	// A bearer token, not a session, is refused: the help is administered by people.
	status, _, _ := p.send(http.MethodGet, "/api/v1/admin/help", "", map[string]string{"Authorization": "Bearer " + p.token})
	if status != http.StatusForbidden {
		t.Errorf("a token reads the help admin: %d", status)
	}
}

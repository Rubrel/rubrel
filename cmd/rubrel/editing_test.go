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

// F-EDIT-05, F-EDIT-02, ADR 0080: through the real server, two people share an entry and a template.
func TestPeopleEditTogetherAndStartFromTemplates(t *testing.T) {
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
	person := func(email string) *person {
		var printed bytes.Buffer
		if err := createAdmin(t.Context(), []string{email}, env(map[string]string{databaseURLEnv: databaseURL}), &printed); err != nil {
			t.Fatal(err)
		}
		p := &person{t: t, url: site.URL, token: strings.TrimSpace(printed.String())}
		p.signInWithoutTheme()
		return p
	}
	ana, ben := person("ana@example.com"), person("ben@example.com")

	ana.admin(http.MethodPost, "/collections", `{"handle": "articles", "name": "Articles", "schema": {"type": "object", "required": ["title"],
		"properties": {"title": {"type": "string"}, "body": {"type": "object"}}}}`, http.StatusCreated)
	const band = `{"type": "section", "attrs": {"id": "band", "locked": true}, "content": []}`
	entries := "/collections/articles/entries"
	made := ana.admin(http.MethodPost, entries, `{"slug": "hello", "data": {"title": "Hello", "body": {"type": "doc", "content": [`+band+`]}}}`, http.StatusCreated)
	entry := entries + "/" + made["id"].(string)

	// The first window holds the lock; the second person is told who, and takes it over. Saving never asks.
	lock := "/admin" + entry + "/lock"
	if got := ana.admin(http.MethodPost, lock, `{"tab": "ana-window-1"}`, http.StatusOK); got["held"] != true || got["holder"] != nil {
		t.Fatalf("Ana's claim = %v", got)
	}
	got := ben.admin(http.MethodPost, lock, `{"tab": "ben-window-1"}`, http.StatusOK)
	if holder, _ := got["holder"].(map[string]any); got["held"] != false || holder["name"] != "ana@example.com" || holder["you"] != false {
		t.Fatalf("Ben's claim = %v", got)
	}
	ben.admin(http.MethodPut, entry, `{"revision": 1, "data": {"title": "Edited by Ben", "body": {"type": "doc", "content": []}}}`, http.StatusOK)
	if got := ben.admin(http.MethodPost, lock+"/take", `{"tab": "ben-window-1"}`, http.StatusOK); got["held"] != true {
		t.Fatalf("take = %v", got)
	}
	if got := ana.admin(http.MethodPost, lock, `{"tab": "ana-window-1"}`, http.StatusOK); got["held"] != false {
		t.Fatalf("Ana after the take-over = %v", got)
	}
	ben.admin(http.MethodDelete, lock, `{"tab": "ben-window-1"}`, http.StatusNoContent)
	ana.admin(http.MethodPost, lock, `{"tab": "bad tab"}`, http.StatusUnprocessableEntity)
	ana.admin(http.MethodPost, "/admin/collections/articles/entries/00000000-0000-0000-0000-000000000000/lock", `{"tab": "ana-window-1"}`, http.StatusNotFound)

	// An entry is saved as a template, and listed with the ones that ship.
	ana.admin(http.MethodPost, "/admin/collections/articles/templates", `{"entry": "`+made["id"].(string)+`", "name": "Weekly", "description": "Every week"}`, http.StatusOK)
	ana.admin(http.MethodPost, "/admin/collections/articles/templates", `{"entry": "`+made["id"].(string)+`", "name": "weekly"}`, http.StatusConflict)
	listed := ben.admin(http.MethodGet, "/admin/collections/articles/templates", "", http.StatusOK)
	all := listed["templates"].([]any)
	if len(all) != 4 || listed["can_manage"] != true || all[3].(map[string]any)["name"] != "Weekly" {
		t.Fatalf("templates = %v", listed)
	}
	ben.admin(http.MethodGet, "/admin/collections/missing/templates", "", http.StatusNotFound)
	ben.admin(http.MethodDelete, "/admin/templates/"+all[3].(map[string]any)["id"].(string), "", http.StatusNoContent)
	ben.admin(http.MethodDelete, "/admin/templates/nope", "", http.StatusNotFound)
}

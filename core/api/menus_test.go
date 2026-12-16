package api_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-CONT-07, ADR-0055: menus and global content through the API.

func TestMenuRoutes(t *testing.T) {
	h := newServer(t, server.Config{Authorizer: api.AllowAll{}})
	create := func(path, body string) response {
		t.Helper()
		r := call(t, h, http.MethodPost, "/api/v1/collections"+path, body)
		if r.status != http.StatusCreated && r.status != http.StatusOK {
			t.Fatalf("POST %s = %d %v", path, r.status, r.body)
		}
		return r
	}
	create("", `{"handle": "pages", "name": "Pages", "url_pattern": "/{slug}", "schema": {"type": "object"}}`)
	if r := create("", `{"handle": "header", "name": "Header", "kind": "menu"}`); r.body["kind"] != "menu" {
		t.Errorf("kind = %v", r.body["kind"])
	}
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/menus/header", ""), 404, "not_found") // nothing published
	page, _ := create("/pages/entries", `{"slug": "about", "data": {"title": "About"}}`).body["id"].(string)
	items, _ := json.Marshal(map[string]any{"items": []any{map[string]any{"entry": page}}})
	menu, _ := create("/header/entries", `{"slug": "header", "data": `+string(items)+`}`).body["id"].(string)
	create("/pages/entries/"+page+"/publish", `{"revision": 1}`)
	create("/header/entries/"+menu+"/publish", `{"revision": 1}`)

	r := call(t, h, http.MethodGet, "/api/v1/menus/header?locale=fr", "")
	got, _ := json.Marshal(r.body["items"])
	if r.status != http.StatusOK || string(got) != `[{"label":"About","url":"/about"}]` {
		t.Fatalf("%d %s", r.status, got)
	}
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/menus/pages", ""), 404, "not_found") // not a menu
	denied := newServer(t, server.Config{Authorizer: refuseAll{}})
	expectProblem(t, call(t, denied, http.MethodGet, "/api/v1/menus/header", ""), 404, "not_found")
}

package api_test

import (
	"net/http"
	"testing"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-RECH-03, ADR-0093: related entries through the API.

func TestRelatedEntriesRoute(t *testing.T) {
	h := newServer(t, server.Config{Authorizer: api.AllowAll{}})
	made := func(path, body string) string {
		t.Helper()
		r := call(t, h, http.MethodPost, "/api/v1/collections"+path, body)
		if r.status != http.StatusCreated {
			t.Fatalf("POST %s = %d %v", path, r.status, r.problem)
		}
		id, _ := r.body["id"].(string)
		return id
	}
	made("", `{"handle": "topics", "name": "Topics", "classification": true, "schema": {"type": "object"}}`)
	made("", `{"handle": "posts", "name": "Posts", "model": {"blueprints": [{"key": "post", "fields": [
		{"key": "title", "type": "text"}, {"key": "topics", "type": "reference", "to": ["topics"], "multiple": true}]}]}}`)
	term := made("/topics/entries", `{"slug": "go", "data": {"title": "Go"}}`)
	pinned := made("/posts/entries", `{"slug": "pinned", "data": {"title": "Pinned"}}`)
	made("/posts/entries", `{"slug": "near", "data": {"title": "Near", "topics": ["`+term+`"]}}`)
	id := made("/posts/entries", `{"slug": "start", "data": {"title": "Start", "topics": ["`+term+`"], "_related": {"pinned": ["`+pinned+`"]}}}`)
	related := "/api/v1/collections/posts/entries/" + id + "/related"

	// Off until the collection turns it on, and changing another setting leaves it as it is.
	if r := call(t, h, http.MethodGet, related, ""); r.status != http.StatusOK || len(r.body["entries"].([]any)) != 0 {
		t.Fatalf("turned off: %d %v", r.status, r.body)
	}
	for _, change := range []string{`{"related": true}`, `{"name": "Articles"}`} {
		if r := call(t, h, http.MethodPatch, "/api/v1/collections/posts", change); r.status != http.StatusOK || r.body["related"] != true {
			t.Fatalf("%s: %d %v %v", change, r.status, r.body, r.problem)
		}
	}
	// The fields screen saves the model after the setting, still based on the version it loaded.
	model := `{"based_on": 1, "model": {"blueprints": [{"key": "post", "fields": [{"key": "title", "type": "text"},
		{"key": "intro", "type": "text"}, {"key": "topics", "type": "reference", "to": ["topics"], "multiple": true}]}]}}`
	if r := call(t, h, http.MethodPut, "/api/v1/collections/posts/model", model); r.status != http.StatusOK || r.body["collection"].(map[string]any)["related"] != true {
		t.Fatalf("saving the model: %d %v %v", r.status, r.body, r.problem)
	}
	expectRelated(t, h, related, pinned)
	if r := call(t, h, http.MethodGet, related+"?limit=1", ""); len(r.body["entries"].([]any)) != 1 {
		t.Errorf("limit: %v", r.body)
	}
	expectProblem(t, call(t, h, http.MethodGet, related+"?limit=21", ""), 400, "invalid_query")
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/collections/posts/entries/00000000-0000-0000-0000-000000000000/related", ""), 404, "not_found")
	denied := newServer(t, server.Config{Authorizer: refuseAll{}})
	if got := call(t, denied, http.MethodGet, related, ""); got.status == http.StatusOK {
		t.Error("listed without permission")
	}
}

// expectRelated wants the pinned entry, then the one that shares the term.
func expectRelated(t *testing.T, h http.Handler, related, pinned string) {
	t.Helper()
	r := call(t, h, http.MethodGet, related, "")
	entries, _ := r.body["entries"].([]any)
	if r.status != http.StatusOK || len(entries) != 2 {
		t.Fatalf("%d %v", r.status, r.body)
	}
	first, second := entries[0].(map[string]any), entries[1].(map[string]any)
	if first["title"] != "Pinned" || first["reason"] != "pinned" || first["pinned_id"] != pinned || first["online"] != false || first["collection"] != "posts" {
		t.Errorf("first = %v", first)
	}
	if second["slug"] != "near" || second["reason"] != "terms" || second["shared_terms"] != 1.0 {
		t.Errorf("second = %v", second)
	}
}

package api_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/seo"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-SEO-01, F-SEO-02, ADR-0051: the settings and redirect routes.

func seoServer(t *testing.T) (http.Handler, func()) {
	t.Helper()
	db := testDB(t)
	h := server.Handler(server.Config{
		Content:    content.NewService(postgres.NewRepository(db)),
		Authorizer: api.AllowAll{},
		SEO:        &seo.Service{Store: postgres.NewSEO(db)},
	})
	return h, db.Close
}

func TestSEOSettingsRoutes(t *testing.T) {
	h, closeDB := seoServer(t)
	r := call(t, h, http.MethodGet, "/api/v1/seo/settings", "")
	if r.status != http.StatusOK || r.body["llms_txt"] != true {
		t.Fatalf("%d %v", r.status, r.body)
	}
	r = call(t, h, http.MethodPut, "/api/v1/seo/settings", `{"title": "My site", "content_signals": {"ai_train": "yes"}}`)
	if r.status != http.StatusOK || r.body["title"] != "My site" {
		t.Fatalf("%d %v", r.status, r.body)
	}
	p := expectProblem(t, call(t, h, http.MethodPut, "/api/v1/seo/settings", `{"title": 3}`), 422, "validation_failed")
	if _, ok := pointers(p)["/title"]; !ok {
		t.Errorf("%+v", p)
	}
	closeDB()
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/seo/settings", ""), 500, "internal_error")
	expectProblem(t, call(t, h, http.MethodPut, "/api/v1/seo/settings", `{}`), 500, "internal_error")
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/redirects", ""), 500, "internal_error")
}

func TestRedirectRoutes(t *testing.T) {
	h, _ := seoServer(t)
	r := call(t, h, http.MethodPost, "/api/v1/redirects", `{"from": "/a", "to": "/b"}`)
	if r.status != http.StatusCreated || r.body["status"] != float64(301) || r.body["automatic"] != false {
		t.Fatalf("%d %v", r.status, r.body)
	}
	id, _ := r.body["id"].(string)
	expectProblem(t, call(t, h, http.MethodPost, "/api/v1/redirects", `{"from": "/a", "to": "/c"}`), 409, "conflict")
	expectProblem(t, call(t, h, http.MethodPost, "/api/v1/redirects", `{"from": "/x", "to": "https://evil.example"}`), 422, "validation_failed")
	r = call(t, h, http.MethodGet, "/api/v1/redirects", "")
	if list, _ := r.body["redirects"].([]any); r.status != http.StatusOK || len(list) != 1 {
		t.Fatalf("%d %v", r.status, r.body)
	}
	if r := call(t, h, http.MethodDelete, "/api/v1/redirects/"+id, ""); r.status != http.StatusNoContent {
		t.Fatalf("%d", r.status)
	}
	expectProblem(t, call(t, h, http.MethodDelete, "/api/v1/redirects/"+id, ""), 404, "not_found")
}

type refuseAll struct{}

func (refuseAll) Authorize(context.Context, capability.Permission) error { return errors.New("no") }

// Without the service the routes do not exist, and without a permission nothing is read or written.
func TestSEORoutesAreGuarded(t *testing.T) {
	off := newServer(t, server.Config{Authorizer: api.AllowAll{}})
	denied := newServer(t, server.Config{SEO: &seo.Service{}, Authorizer: refuseAll{}})
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/seo/settings", ""},
		{http.MethodPut, "/api/v1/seo/settings", "{}"},
		{http.MethodGet, "/api/v1/redirects", ""},
		{http.MethodPost, "/api/v1/redirects", `{"from": "/a", "to": "/b"}`},
		{http.MethodDelete, "/api/v1/redirects/manual-1", ""},
	} {
		if r := call(t, off, c.method, c.path, c.body); r.status != http.StatusNotFound {
			t.Errorf("off %s %s: %d", c.method, c.path, r.status)
		}
		want := http.StatusForbidden
		if c.method == http.MethodGet {
			want = http.StatusNotFound // a refused read says nothing exists
		}
		if r := call(t, denied, c.method, c.path, c.body); r.status != want || strings.Contains(r.problem.Detail, "settings") {
			t.Errorf("denied %s %s: %d, want %d", c.method, c.path, r.status, want)
		}
	}
}

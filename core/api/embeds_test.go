package api_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/embeds"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-EDIT-01, ADR-0102: the providers of embedded videos.

type titles struct{}

func (titles) Do(context.Context, outbound.Request) (outbound.Response, error) {
	return outbound.Response{Status: http.StatusOK, Body: []byte(`{"title":"A tour"}`)}, nil
}

func TestEmbedRoutes(t *testing.T) {
	db := testDB(t)
	h := server.Handler(server.Config{
		Content:    content.NewService(postgres.NewRepository(db)),
		Authorizer: api.AllowAll{},
		Embeds:     &embeds.Service{Store: postgres.NewEmbeds(db), Fetch: titles{}},
	})
	enabled := func(r response) []string {
		t.Helper()
		var on []string
		list, _ := r.body["providers"].([]any)
		if r.status != http.StatusOK || len(list) != len(embeds.Providers) {
			t.Fatalf("%d %v", r.status, r.body)
		}
		for _, item := range list {
			if p, _ := item.(map[string]any); p["enabled"] == true {
				on = append(on, p["name"].(string))
			}
		}
		return on
	}
	const settings, video = "/api/v1/embeds/settings", "/api/v1/embeds/video?url=https://vimeo.com/76979871"
	if on := enabled(call(t, h, http.MethodGet, settings, "")); len(on) != 0 {
		t.Errorf("on by default: %v", on)
	}
	if r := call(t, h, http.MethodGet, video, ""); r.status != http.StatusOK || r.body["enabled"] != false || r.body["title"] != nil || r.body["provider"] != "Vimeo" {
		t.Errorf("off: %d %v", r.status, r.body)
	}
	if on := enabled(call(t, h, http.MethodPut, settings, `{"providers": ["vimeo"]}`)); !slices.Equal(on, []string{"vimeo"}) {
		t.Errorf("saved %v", on)
	}
	if r := call(t, h, http.MethodGet, video, ""); r.body["enabled"] != true || r.body["title"] != "A tour" || r.body["page"] != "https://vimeo.com/76979871" {
		t.Errorf("on: %d %v", r.status, r.body)
	}
	p := expectProblem(t, call(t, h, http.MethodPut, settings, `{"providers": ["evil"]}`), 422, "validation_failed")
	if _, ok := pointers(p)["/providers"]; !ok {
		t.Errorf("%+v", p)
	}
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/embeds/video?url=https://evil.example/1", ""), 422, "validation_failed")
	db.Close()
	expectProblem(t, call(t, h, http.MethodGet, settings, ""), 500, "internal_error")
	expectProblem(t, call(t, h, http.MethodPut, settings, `{"providers": []}`), 500, "internal_error")
	expectProblem(t, call(t, h, http.MethodGet, video, ""), 500, "internal_error")
}

func TestEmbedRoutesAreGuarded(t *testing.T) {
	absent := newServer(t, server.Config{Authorizer: api.AllowAll{}})
	denied := newServer(t, server.Config{Embeds: &embeds.Service{}, Authorizer: refuseAll{}})
	for _, route := range [][3]string{
		{http.MethodGet, "/api/v1/embeds/settings", ""},
		{http.MethodPut, "/api/v1/embeds/settings", `{"providers": []}`},
		{http.MethodGet, "/api/v1/embeds/video?url=x", ""},
	} {
		expectProblem(t, call(t, absent, route[0], route[1], route[2]), 404, "not_found")
		want := http.StatusNotFound // a refused read says nothing exists
		if route[1] != "/api/v1/embeds/settings" || route[0] == http.MethodPut {
			want = http.StatusForbidden
		}
		if r := call(t, denied, route[0], route[1], route[2]); r.status != want {
			t.Errorf("%s %s: %d, want %d", route[0], route[1], r.status, want)
		}
	}
}

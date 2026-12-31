package api_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-I18N-01, ADR-0091: the languages of a site and the translations of an entry through the API.

func TestLanguageRoutes(t *testing.T) {
	h := newServer(t, server.Config{Authorizer: api.AllowAll{}})
	if r := call(t, h, http.MethodGet, "/api/v1/locales", ""); r.status != http.StatusOK || r.body["default"] != "en" {
		t.Fatalf("%d %v", r.status, r.body)
	}
	call(t, h, http.MethodPost, "/api/v1/collections", `{"handle": "pages", "name": "Pages", "schema": {"type": "object"}}`)
	id, _ := call(t, h, http.MethodPost, "/api/v1/collections/pages/entries", `{"slug": "about", "data": {"title": "About"}}`).body["id"].(string)
	translations := "/api/v1/collections/pages/entries/" + id + "/translations"
	expectProblem(t, call(t, h, http.MethodPost, translations, `{"locale": "fr"}`), 422, "validation_failed")
	expectProblem(t, call(t, h, http.MethodPut, "/api/v1/locales", `{"default": "English"}`), 422, "validation_failed")
	if r := call(t, h, http.MethodPut, "/api/v1/locales", `{"default": "en", "others": ["fr"]}`); r.status != http.StatusOK {
		t.Fatalf("%d %v", r.status, r.problem)
	}
	expectProblem(t, call(t, h, http.MethodPut, "/api/v1/locales", `{"default": "fr"}`), 409, "conflict")
	if r := call(t, h, http.MethodPost, translations, `{"locale": "fr", "slug": "a-propos"}`); r.status != http.StatusCreated || r.body["locale"] != "fr" {
		t.Fatalf("%d %v %v", r.status, r.body, r.problem)
	}
	expectProblem(t, call(t, h, http.MethodPost, translations, `{"locale": "fr"}`), 409, "conflict")
	r := call(t, h, http.MethodGet, translations, "")
	all, _ := r.body["translations"].([]any)
	if r.status != http.StatusOK || len(all) != 2 || all[0].(map[string]any)["locale"] != "en" || all[1].(map[string]any)["slug"] != "a-propos" {
		t.Fatalf("%d %v", r.status, r.body)
	}
	// Spec: ADR-0103: new text in the source marks its translation, in both answers.
	if r := call(t, h, http.MethodPut, "/api/v1/collections/pages/entries/"+id, `{"data": {"title": "About us"}}`); r.status != http.StatusOK {
		t.Fatalf("%d %v", r.status, r.problem)
	}
	all, _ = call(t, h, http.MethodGet, translations, "").body["translations"].([]any)
	listed, _ := call(t, h, http.MethodGet, "/api/v1/collections/pages/entries?fields=locale&filter="+url.QueryEscape(`{"locale": "fr"}`), "").body["entries"].([]any)
	if len(all) != 2 || all[0].(map[string]any)["outdated"] != nil || all[1].(map[string]any)["outdated"] != true ||
		len(listed) != 1 || listed[0].(map[string]any)["outdated"] != true {
		t.Errorf("%v, %v", all, listed)
	}
	missing := "/api/v1/collections/pages/entries/00000000-0000-0000-0000-000000000000/translations"
	expectProblem(t, call(t, h, http.MethodGet, missing, ""), 404, "not_found")
	denied := newServer(t, server.Config{Authorizer: refuseAll{}})
	for _, target := range []string{"/api/v1/locales", translations} {
		if got := call(t, denied, http.MethodGet, target, ""); got.status == http.StatusOK {
			t.Errorf("GET %s was allowed", target)
		}
	}
	if got := call(t, denied, http.MethodPost, translations, `{"locale": "fr"}`); got.status == http.StatusCreated {
		t.Error("translated without permission")
	}
	if got := call(t, denied, http.MethodPut, "/api/v1/locales", `{"default": "en"}`); got.status == http.StatusOK {
		t.Error("languages changed without permission")
	}
}

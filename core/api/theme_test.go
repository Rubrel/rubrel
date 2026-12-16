package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: ADR-0042 (milestone 11), ADR-0011 (resolve). Headless clients read the theme's styles and ask
// for an entry's resolved blocks.

func TestThemeStylesDescribeTheThemeForHeadlessClients(t *testing.T) {
	h := server.Handler(server.Config{Authorizer: api.AllowAll{}, Styles: theme(t)})
	r := call(t, h, http.MethodGet, "/api/v1/theme/styles", "")
	if r.status != http.StatusOK || !strings.HasPrefix(r.body["stylesheet"].(string), "/_rubrel/theme/styles.") || !strings.HasSuffix(r.body["stylesheet"].(string), ".css") {
		t.Fatalf("%d %v", r.status, r.body)
	}
	tokens := r.body["tokens"].(map[string]any)
	spacing := tokens["spacing"].([]any)[0].(map[string]any)
	if spacing["name"] != "space-4" || spacing["value"] != "1rem" || tokens["color"] == nil || tokens["radius"] != nil {
		t.Errorf("tokens: %v", tokens)
	}
	breakpoints := r.body["breakpoints"].([]any)
	if len(breakpoints) != 2 || breakpoints[0].(map[string]any)["min_width"] != "48rem" || r.body["layout"].(map[string]any)["wide"] != "70rem" {
		t.Errorf("breakpoints %v, layout %v", breakpoints, r.body["layout"])
	}
	if custom := r.body["custom"].(map[string]any); custom["spacing"] != true || custom["color"] != false || custom["max_length"] != "10rem" {
		t.Errorf("custom: %v", custom)
	}
}

func TestThemeStylesNeedAThemeAndAPermission(t *testing.T) {
	noTheme := server.Handler(server.Config{Authorizer: api.AllowAll{}})
	expectProblem(t, call(t, noTheme, http.MethodGet, "/api/v1/theme/styles", ""), http.StatusNotFound, problem.NotFound)
	anonymous := server.Handler(server.Config{Styles: theme(t)})
	expectProblem(t, call(t, anonymous, http.MethodGet, "/api/v1/theme/styles", ""), http.StatusUnauthorized, problem.Unauthenticated)
	refused := server.Handler(server.Config{Authorizer: refuse{}, Styles: theme(t)})
	expectProblem(t, call(t, refused, http.MethodGet, "/api/v1/theme/styles", ""), http.StatusNotFound, problem.NotFound)
}

const styledData = `{"title": "Styled", "body": {"type": "doc", "content": [
	{"type": "group", "attrs": {"id": "b1", "anchor": "top", "className": "promo", "style": {"spacing": {"padding": {"top": "space-4"}}}}}]}}`

func TestEntriesResolveTheirStylesOnRequest(t *testing.T) {
	const pages = `{"handle": "pages", "name": "Pages", "schema": {"type": "object", "properties": {"title": {"type": "string"}, "body": {"type": "object"}}}}`
	h := newServer(t, server.Config{Authorizer: stylesGate{manage: true}, Styles: theme(t)})
	call(t, h, http.MethodPost, "/api/v1/collections", pages)
	id := call(t, h, http.MethodPost, "/api/v1/collections/pages/entries", `{"slug": "home", "data": `+styledData+`}`).body["id"].(string)

	plain := call(t, h, http.MethodGet, "/api/v1/collections/pages/entries/"+id, "")
	if plain.status != http.StatusOK || plain.body["resolved"] != nil {
		t.Fatalf("the data is as stored unless asked: %d %v", plain.status, plain.body)
	}
	for name, target := range map[string]string{
		"one entry": "/api/v1/collections/pages/entries/" + id + "?resolve=styles",
		"a list":    "/api/v1/collections/pages/entries?resolve=styles",
	} {
		r := call(t, h, http.MethodGet, target, "")
		entry := r.body
		if list, ok := r.body["entries"].([]any); ok {
			entry = list[0].(map[string]any)
		}
		resolved, _ := entry["resolved"].(map[string]any)
		if r.status != http.StatusOK || resolved == nil {
			t.Fatalf("%s: %d %v", name, r.status, r.body)
		}
		block := resolved["blocks"].([]any)[0].(map[string]any)
		if block["path"] != "/body/content/0" || block["html_id"] != "top" || block["block_id"] != "b1" || len(block["classes"].([]any)) != 2 ||
			block["values"].(map[string]any)["padding-block-start"].(map[string]any)["base"] != "1rem" || !strings.HasSuffix(resolved["stylesheet"].(string), ".css") {
			t.Errorf("%s: %v", name, resolved)
		}
		if strings.Contains(entry["data"].(map[string]any)["body"].(map[string]any)["type"].(string), "classes") {
			t.Errorf("%s: the stored data is untouched", name)
		}
	}
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/collections/pages/entries?resolve=nope", ""), http.StatusBadRequest, problem.InvalidQuery)
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/collections/pages/entries/"+id+"?resolve=nope", ""), http.StatusBadRequest, problem.InvalidQuery)

	bare := newServer(t, server.Config{Authorizer: api.AllowAll{}})
	call(t, bare, http.MethodPost, "/api/v1/collections", pages)
	expectProblem(t, call(t, bare, http.MethodGet, "/api/v1/collections/pages/entries?resolve=styles", ""), http.StatusNotFound, problem.NotFound)
}

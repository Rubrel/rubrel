package api_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-CONT-01, F-CONT-05, F-CONT-09, ADR-0050: the content model over HTTP.

const talks = `{"handle": "talks", "name": "Talks", "model": {"blueprints": [{"key": "default", "fields": [
	{"key": "title", "type": "text", "required": true}, {"key": "summary", "type": "textarea", "label": "Summary"}]}]}}`

const titleOnly = `{"blueprints": [{"key": "default", "fields": [{"key": "title", "type": "text", "required": true}]}]}`

func TestTheModelIsEditedPreviewedAndUndone(t *testing.T) {
	h := newServer(t, server.Config{Authorizer: api.AllowAll{}})
	const base = "/api/v1/collections/talks"
	r := call(t, h, http.MethodPost, "/api/v1/collections", talks)
	if r.status != http.StatusCreated || r.body["model"] == nil || r.body["definition"] == nil {
		t.Fatalf("create = %d %v", r.status, r.body)
	}
	r = call(t, h, http.MethodPost, base+"/entries", `{"slug": "go", "data": {"title": "Go", "summary": "About Go"}}`)
	if r.status != http.StatusCreated {
		t.Fatalf("entry = %d %+v", r.status, r.problem)
	}
	id := r.body["id"].(string)

	change := func(extra string) response {
		return call(t, h, http.MethodPut, base+"/model", `{"based_on": 1, "model": `+titleOnly+extra+`}`)
	}
	r = change(`, "dry_run": true`)
	impact, _ := r.body["impact"].(map[string]any)
	if r.status != http.StatusOK || impact["refused"] != float64(1) || r.body["collection"] != nil {
		t.Fatalf("dry run = %d %v", r.status, r.body)
	}
	p := expectProblem(t, change(""), http.StatusConflict, problem.Conflict)
	if pointers(p)["/entries/"+id+"/data/summary"] != "removed" || !strings.Contains(p.Detail, "lose data") {
		t.Fatalf("refusal = %+v", p)
	}
	r = change(`, "migrations": [{"op": "drop", "field": "summary"}]`)
	if r.status != http.StatusOK || r.body["collection"].(map[string]any)["schema_version"] != float64(2) {
		t.Fatalf("revise = %d %+v %v", r.status, r.problem, r.body)
	}

	r = call(t, h, http.MethodGet, base+"/schema/revisions", "")
	var history struct{ Revisions []api.SchemaVersion }
	raw, _ := json.Marshal(r.body)
	if err := json.Unmarshal(raw, &history); err != nil || len(history.Revisions) != 2 || history.Revisions[0].Version != 2 {
		t.Fatalf("history = %d %s", r.status, raw)
	}
	r = call(t, h, http.MethodPost, base+"/schema/revert", `{"based_on": 2, "to": 1}`)
	if r.status != http.StatusOK || r.body["schema_version"] != float64(3) {
		t.Fatalf("revert = %d %+v %v", r.status, r.problem, r.body)
	}

	checkModelRefusals(t, h, base)
}

func checkModelRefusals(t *testing.T, h http.Handler, base string) {
	t.Helper()
	for name, tc := range map[string]struct {
		method, path, body string
		status             int
	}{
		"invalid model":      {http.MethodPut, "/model", `{"based_on": 3, "model": {"blueprints": []}}`, 422},
		"invalid dry run":    {http.MethodPut, "/model", `{"based_on": 3, "dry_run": true, "model": {"blueprints": []}}`, 422},
		"stale":              {http.MethodPut, "/model", `{"based_on": 1, "model": ` + titleOnly + `}`, 409},
		"stale revert":       {http.MethodPost, "/schema/revert", `{"based_on": 1, "to": 1}`, 409},
		"unknown version":    {http.MethodPost, "/schema/revert", `{"based_on": 3, "to": 9}`, 404},
		"unknown collection": {http.MethodGet, "x/schema/revisions", "", 404},
	} {
		if r := call(t, h, tc.method, base+tc.path, tc.body); r.status != tc.status {
			t.Errorf("%s = %d %+v, want %d", name, r.status, r.problem, tc.status)
		}
	}
	for _, body := range []string{`{"handle": "bad", "name": "Bad", "model": {"blueprints": []}}`} {
		expectProblem(t, call(t, h, http.MethodPost, "/api/v1/collections", body), http.StatusUnprocessableEntity, problem.ValidationFailed)
	}
}

func TestOnlyTheSchemaManagerEditsTheModel(t *testing.T) {
	h := newServer(t, server.Config{})
	const base = "/api/v1/collections/talks"
	for i, r := range []response{
		call(t, h, http.MethodPut, base+"/model", `{"based_on": 1, "model": `+titleOnly+`}`),
		call(t, h, http.MethodGet, base+"/schema/revisions", ""),
		call(t, h, http.MethodPost, base+"/schema/revert", `{"based_on": 1, "to": 1}`),
	} {
		if r.status != http.StatusUnauthorized {
			t.Errorf("request %s = %d, want 401", strconv.Itoa(i), r.status)
		}
	}
}

func TestAReferencedEntryIsShownAndConfirmed(t *testing.T) {
	h := newServer(t, server.Config{Authorizer: api.AllowAll{}})
	const base = "/api/v1/collections/talks"
	call(t, h, http.MethodPost, "/api/v1/collections", `{"handle": "talks", "name": "Talks", "model": {"blueprints": [{"key": "default", "fields": [
		{"key": "title", "type": "text"}, {"key": "next", "type": "reference", "to": ["talks"]}]}]}}`)
	first := call(t, h, http.MethodPost, base+"/entries", `{"slug": "first", "data": {"title": "First"}}`).body["id"].(string)
	call(t, h, http.MethodPost, base+"/entries", `{"slug": "second", "data": {"title": "Second", "next": "`+first+`"}}`)
	r := call(t, h, http.MethodGet, base+"/entries/"+first+"/references", "")
	if list, _ := r.body["entries"].([]any); r.status != http.StatusOK || len(list) != 1 || r.body["others"] != float64(0) {
		t.Fatalf("references = %d %+v %v", r.status, r.problem, r.body)
	}
	expectProblem(t, call(t, h, http.MethodDelete, base+"/entries/"+first, ""), http.StatusConflict, problem.Conflict)
	if r := call(t, h, http.MethodDelete, base+"/entries/"+first+"?confirm=references", ""); r.status != http.StatusNoContent {
		t.Fatalf("confirmed delete = %d %+v", r.status, r.problem)
	}
	expectProblem(t, call(t, h, http.MethodGet, base+"/entries/"+first+"/references", ""), http.StatusNotFound, problem.NotFound)
	if r := call(t, newServer(t, server.Config{}), http.MethodGet, base+"/entries/"+first+"/references", ""); r.status != http.StatusUnauthorized {
		t.Errorf("anonymous = %d", r.status)
	}
}

func TestAFieldSetChangesEveryCollectionThatIncludesIt(t *testing.T) {
	h := newServer(t, server.Config{Authorizer: api.AllowAll{}})
	const sets = "/api/v1/field-sets"
	seo := func(based, fields string) string {
		return `{"based_on": ` + based + `, "name": "SEO", "fields": [` + fields + `]}`
	}
	const summary, image = `{"key": "summary", "type": "text"}`, `{"key": "image", "type": "text"}`
	if r := call(t, h, http.MethodPost, sets, `{"handle": "seo", "name": "SEO", "fields": [`+summary+`]}`); r.status != http.StatusCreated {
		t.Fatalf("create = %d %+v", r.status, r.problem)
	}
	for _, handle := range []string{"talks", "posts"} {
		r := call(t, h, http.MethodPost, "/api/v1/collections", `{"handle": "`+handle+`", "name": "N", "model": {"blueprints": [{"key": "default", "fields": [
			{"key": "title", "type": "text"}, {"type": "set", "set": "seo"}]}]}}`)
		if r.status != http.StatusCreated {
			t.Fatalf("collection = %d %+v", r.status, r.problem)
		}
	}
	call(t, h, http.MethodPost, "/api/v1/collections/talks/entries", `{"slug": "a", "data": {"title": "A", "summary": "S"}}`)
	if r := call(t, h, http.MethodPut, sets+"/seo", seo("1", summary+","+image)); r.status != http.StatusOK {
		t.Fatalf("revise = %d %+v", r.status, r.problem)
	}
	for _, handle := range []string{"talks", "posts"} {
		if r := call(t, h, http.MethodPost, "/api/v1/collections/"+handle+"/entries", `{"slug": "b", "data": {"image": "i"}}`); r.status != http.StatusCreated {
			t.Errorf("%s follows the set: %d %+v", handle, r.status, r.problem)
		}
	}
	// Removing a field that holds data in one collection changes neither.
	expectProblem(t, call(t, h, http.MethodPut, sets+"/seo", seo("2", image)), http.StatusConflict, problem.Conflict)
	r := call(t, h, http.MethodGet, sets, "")
	list, _ := r.body["field_sets"].([]any)
	if first, _ := list[0].(map[string]any); first["version"] != float64(2) {
		t.Errorf("sets = %v", r.body)
	}
	expectProblem(t, call(t, h, http.MethodPut, sets+"/seo", seo("1", summary)), http.StatusConflict, problem.Conflict)
	expectProblem(t, call(t, h, http.MethodPut, sets+"/nope", seo("1", summary)), http.StatusNotFound, problem.NotFound)
	expectProblem(t, call(t, h, http.MethodPut, sets+"/seo", seo("2", `{"key": "title", "type": "text"}`)), http.StatusUnprocessableEntity, problem.ValidationFailed)
	expectProblem(t, call(t, h, http.MethodPost, sets, `{"handle": "Bad Handle", "name": "B", "fields": []}`), http.StatusUnprocessableEntity, problem.ValidationFailed)
	expectProblem(t, call(t, h, http.MethodPost, sets, `{"handle": "x", "name": "", "fields": []}`), http.StatusUnprocessableEntity, problem.ValidationFailed)
	expectProblem(t, call(t, h, http.MethodDelete, sets+"/seo", ""), http.StatusUnprocessableEntity, problem.ValidationFailed)
	call(t, h, http.MethodPost, sets, `{"handle": "unused", "name": "U", "fields": [`+summary+`]}`)
	if r := call(t, h, http.MethodDelete, sets+"/unused", ""); r.status != http.StatusNoContent {
		t.Errorf("delete = %d %+v", r.status, r.problem)
	}
	expectProblem(t, call(t, h, http.MethodDelete, sets+"/unused", ""), http.StatusNotFound, problem.NotFound)
	anonymous := newServer(t, server.Config{})
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if r := call(t, anonymous, method, sets, `{"handle": "a", "name": "A", "fields": []}`); r.status != http.StatusUnauthorized {
			t.Errorf("anonymous %s = %d", method, r.status)
		}
	}
}

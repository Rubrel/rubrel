package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-CONT-09, ADR-0003, ADR-0094: the schema as files over HTTP.

const schemaFiles = "/api/v1/schema/files"

func TestTheSchemaIsExportedAndImported(t *testing.T) {
	h := newServer(t, server.Config{Authorizer: api.AllowAll{}})
	if r := call(t, h, http.MethodPost, "/api/v1/collections", talks); r.status != http.StatusCreated {
		t.Fatalf("create = %d", r.status)
	}
	if r := call(t, h, http.MethodPost, "/api/v1/collections/talks/entries", `{"slug": "go", "data": {"title": "Go", "summary": "About"}}`); r.status != http.StatusCreated {
		t.Fatalf("entry = %d", r.status)
	}
	r := call(t, h, http.MethodGet, schemaFiles, "")
	exported, _ := json.Marshal(r.body["files"])
	if r.status != http.StatusOK || !strings.Contains(string(exported), "collections/talks.json") {
		t.Fatalf("export = %d %s", r.status, exported)
	}
	send := func(content, extra string) response {
		body, _ := json.Marshal([]map[string]string{{"path": "collections/talks.json", "content": content}})
		return call(t, h, http.MethodPost, schemaFiles, `{"files": `+string(body)+extra+`}`)
	}
	next := `{"name": "Talks", "sort": "date", "model": ` + titleOnly + `}`
	r = send(next, `, "dry_run": true`)
	if impact, _ := r.body["impact"].(map[string]any); r.status != http.StatusOK || impact["refused"] != float64(1) {
		t.Fatalf("dry run = %d %v", r.status, r.body)
	}
	expectProblem(t, send(next, ""), http.StatusConflict, problem.Conflict)
	p := expectProblem(t, send(`{"nope": 1}`, ""), http.StatusUnprocessableEntity, problem.ValidationFailed)
	if !strings.Contains(p.Detail, "collections/talks.json") {
		t.Errorf("problem = %+v: it names the file", p)
	}
	r = send(next, `, "migrations": {"talks": [{"op": "drop", "field": "summary"}]}`)
	if changed, _ := r.body["changed"].([]any); r.status != http.StatusOK || len(changed) != 1 {
		t.Fatalf("import = %d %+v %v", r.status, r.problem, r.body)
	}
}

func TestTheSchemaFilesNeedTheSchemaPermission(t *testing.T) {
	h := newServer(t, server.Config{Authorizer: api.DenyAll{}})
	for _, c := range [][2]string{{http.MethodGet, ""}, {http.MethodPost, `{"files": []}`}} {
		if r := call(t, h, c[0], schemaFiles, c[1]); r.status != http.StatusUnauthorized && r.status != http.StatusForbidden {
			t.Errorf("%s = %d", c[0], r.status)
		}
	}
}

package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/model"

	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/server"
)

// End-to-end tests of the public API (ADR 0005, ADR 0011, F-CONT-01, F-CONT-09): HTTP requests through
// the whole server, on PostgreSQL. They need RUBREL_TEST_DATABASE_URL (see databasetest).

// testDB returns a migrated schema of the test's own.
func testDB(t *testing.T) *database.Pool {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatalf("Migrate() = %v", err)
	}
	return db
}

func newServer(t *testing.T, cfg server.Config) http.Handler {
	t.Helper()
	cfg.Content = content.NewService(postgres.NewRepository(testDB(t)))
	return server.Handler(cfg)
}

type response struct {
	status  int
	header  http.Header
	body    map[string]any
	problem problem.Problem
}

func call(t *testing.T, h http.Handler, method, target, body string) response {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return serve(t, h, req)
}

// serve sends a request and reads the response, problem included.
func serve(t *testing.T, h http.Handler, req *http.Request) response {
	t.Helper()
	method, target := req.Method, req.URL.String()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	r := response{status: rec.Code, header: rec.Header()}
	raw := rec.Body.Bytes()
	_ = json.Unmarshal(raw, &r.body)
	if strings.HasPrefix(r.header.Get("Content-Type"), "application/problem+json") {
		if err := json.Unmarshal(raw, &r.problem); err != nil {
			t.Fatalf("%s %s: problem body %s: %v", method, target, raw, err)
		}
	}
	return r
}

// expectProblem checks the ADR 0011 format: status, stable code, request ID and instance.
func expectProblem(t *testing.T, r response, status int, code string) problem.Problem {
	t.Helper()
	p := r.problem
	if r.status != status || p.Status != status || p.Code != code {
		t.Fatalf("response %d %+v, want a %d %s problem", r.status, p, status, code)
	}
	if p.RequestID == "" || p.RequestID != r.header.Get(api.RequestIDHeader) || p.Instance == "" || !strings.HasPrefix(p.Type, problem.TypeBase) {
		t.Fatalf("problem %+v, want the request ID of header %q, an instance and a type URL", p, r.header.Get(api.RequestIDHeader))
	}
	return p
}

func pointers(p problem.Problem) map[string]string {
	out := map[string]string{}
	for _, f := range p.Errors {
		out[f.Pointer] = f.Code
	}
	return out
}

const articles = `{"handle": "articles", "name": "Articles", "schema": {"type": "object", "required": ["title"],
	"properties": {"title": {"type": "string", "minLength": 2}, "views": {"type": "integer"}}}}`

// Deny by default (ADR 0013): without an authorizer, every request is unauthenticated.
func TestEveryRequestIsRefusedWithoutAnAuthorizer(t *testing.T) {
	h := newServer(t, server.Config{})
	r := call(t, h, http.MethodGet, "/api/v1/collections", "")
	expectProblem(t, r, http.StatusUnauthorized, problem.Unauthenticated)
	if r.header.Get("Cache-Control") != "private, no-store" || r.header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers %v, want no shared caching and nosniff", r.header)
	}
	expectProblem(t, call(t, h, http.MethodPost, "/api/v1/collections/articles/entries", `{"data": {}}`), http.StatusUnauthorized, problem.Unauthenticated)
}

// refuse grants nothing but reads of one collection's entries.
type refuse struct{}

func (refuse) Authorize(_ context.Context, p capability.Permission) error {
	if p.Resource == "entries" && p.Qualifier == "open" && p.ReadOnly() {
		return nil
	}
	return errors.New("not granted")
}

// A refused read is a 404, as if the target did not exist; a refused write is a 403 (ADR 0011).
func TestRefusedReadsAreNotFoundAndRefusedWritesForbidden(t *testing.T) {
	h := newServer(t, server.Config{Authorizer: refuse{}})
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/collections/secret/entries", ""), http.StatusNotFound, problem.NotFound)
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/collections", ""), http.StatusNotFound, problem.NotFound)
	expectProblem(t, call(t, h, http.MethodPost, "/api/v1/collections", articles), http.StatusForbidden, problem.Forbidden)
	expectProblem(t, call(t, h, http.MethodDelete, "/api/v1/collections/open/entries/x", ""), http.StatusForbidden, problem.Forbidden)
	// Allowed to read, but the collection does not exist.
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/collections/open/entries", ""), http.StatusNotFound, problem.NotFound)
}

func TestCollectionsThroughTheAPI(t *testing.T) {
	h := newServer(t, server.Config{Authorizer: api.AllowAll{}})
	created := call(t, h, http.MethodPost, "/api/v1/collections", articles)
	if created.status != http.StatusCreated || created.body["sort"] != "date" || created.body["schema_version"] != 1.0 || created.body["schema"] == nil {
		t.Fatalf("create = %d %v, want 201 with the date sort, schema version 1 and the schema", created.status, created.body)
	}
	expectProblem(t, call(t, h, http.MethodPost, "/api/v1/collections", articles), http.StatusConflict, problem.Conflict)
	bad := expectProblem(t, call(t, h, http.MethodPost, "/api/v1/collections", `{"handle": "x", "name": "X", "schema": {"type": "nope"}}`),
		http.StatusUnprocessableEntity, problem.ValidationFailed)
	if pointers(bad)["/schema"] != "invalid_schema" {
		t.Fatalf("errors = %+v, want invalid_schema at /schema", bad.Errors)
	}
	expectProblem(t, call(t, h, http.MethodPost, "/api/v1/collections", `{"handle": "Bad Handle", "name": "X", "schema": {}}`),
		http.StatusUnprocessableEntity, problem.ValidationFailed)

	list := call(t, h, http.MethodGet, "/api/v1/collections", "")
	if all, _ := list.body["collections"].([]any); list.status != http.StatusOK || len(all) != 1 {
		t.Fatalf("list = %d %v, want one collection", list.status, list.body)
	}
	patched := call(t, h, http.MethodPatch, "/api/v1/collections/articles", `{"name": "News", "icon": "newspaper"}`)
	if patched.status != http.StatusOK || patched.body["name"] != "News" || patched.body["icon"] != "newspaper" || patched.body["sort"] != "date" {
		t.Fatalf("patch = %d %v, want the new name and icon, the sort kept", patched.status, patched.body)
	}
	expectProblem(t, call(t, h, http.MethodPatch, "/api/v1/collections/articles", `{"sort": "random"}`), http.StatusUnprocessableEntity, problem.ValidationFailed)
	expectProblem(t, call(t, h, http.MethodPatch, "/api/v1/collections/missing", `{}`), http.StatusNotFound, problem.NotFound)
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/collections/missing", ""), http.StatusNotFound, problem.NotFound)

	revised := call(t, h, http.MethodPut, "/api/v1/collections/articles/schema", `{"based_on": 1, "schema": {"type": "object"}}`)
	if revised.status != http.StatusOK || revised.body["schema_version"] != 2.0 {
		t.Fatalf("revise = %d %v, want schema version 2", revised.status, revised.body)
	}
	expectProblem(t, call(t, h, http.MethodPut, "/api/v1/collections/articles/schema", `{"based_on": 1, "schema": {}}`), http.StatusConflict, problem.Conflict)

	got := call(t, h, http.MethodGet, "/api/v1/collections/articles", "")
	if got.status != http.StatusOK || got.body["schema_version"] != 2.0 {
		t.Fatalf("get = %d %v", got.status, got.body)
	}
	if r := call(t, h, http.MethodDelete, "/api/v1/collections/articles", ""); r.status != http.StatusNoContent {
		t.Fatalf("delete = %d %v, want 204", r.status, r.body)
	}
	expectProblem(t, call(t, h, http.MethodDelete, "/api/v1/collections/articles", ""), http.StatusNotFound, problem.NotFound)
}

// articlesWithEntries serves a collection "articles" with three entries, and an empty "pages".
func articlesWithEntries(t *testing.T) (http.Handler, []string) {
	t.Helper()
	h := newServer(t, server.Config{Authorizer: api.AllowAll{}})
	call(t, h, http.MethodPost, "/api/v1/collections", articles)
	call(t, h, http.MethodPost, "/api/v1/collections", strings.Replace(articles, `"articles"`, `"pages"`, 1))
	var ids []string
	for _, slug := range []string{"one", "two", "three"} {
		r := call(t, h, http.MethodPost, entriesPath, `{"slug": "`+slug+`", "data": {"title": "Title `+slug+`", "views": 3}}`)
		if r.status != http.StatusCreated || r.body["status"] != "draft" || r.body["locale"] != "en" || r.body["collection"] != "articles" {
			t.Fatalf("create = %d %v, want a 201 draft", r.status, r.body)
		}
		ids = append(ids, r.body["id"].(string))
	}
	return h, ids
}

const entriesPath = "/api/v1/collections/articles/entries"

func TestEntryValidationThroughTheAPI(t *testing.T) {
	h, _ := articlesWithEntries(t)
	invalid := expectProblem(t, call(t, h, http.MethodPost, entriesPath, `{"slug": "bad", "data": {"title": "x", "views": "many"}}`),
		http.StatusUnprocessableEntity, problem.ValidationFailed)
	if got := pointers(invalid); got["/data/title"] != "minLength" || got["/data/views"] != "type" || invalid.Detail != "2 fields are invalid." {
		t.Fatalf("validation problem %+v, want minLength at /data/title and type at /data/views", invalid)
	}
	missing := expectProblem(t, call(t, h, http.MethodPost, entriesPath, `{"slug": "bad", "data": {}}`), http.StatusUnprocessableEntity, problem.ValidationFailed)
	if pointers(missing)["/data/title"] != "required" {
		t.Fatalf("validation problem %+v, want required at /data/title", missing)
	}
	expectProblem(t, call(t, h, http.MethodPost, entriesPath, `{"slug": "one", "data": {"title": "Again"}}`), http.StatusConflict, problem.Conflict)
	expectProblem(t, call(t, h, http.MethodPost, "/api/v1/collections/missing/entries", `{"slug": "x", "data": {}}`), http.StatusNotFound, problem.NotFound)
}

func TestListingEntriesThroughTheAPI(t *testing.T) {
	h, _ := articlesWithEntries(t)
	query := url.Values{"filter": {`{"views": {"gte": 3}, "slug": {"ne": "two"}}`}, "sort": {"slug"}, "fields": {"title,slug"}, "page[size]": {"1"}}
	first := call(t, h, http.MethodGet, entriesPath+"?"+query.Encode(), "")
	entries, _ := first.body["entries"].([]any)
	page, _ := first.body["page"].(map[string]any)
	if first.status != http.StatusOK || len(entries) != 1 || page["next"] == nil {
		t.Fatalf("list = %d %v, want one entry and a next cursor", first.status, first.body)
	}
	if e := entries[0].(map[string]any); e["slug"] != "one" || e["data"].(map[string]any)["views"] != nil || e["created_at"] != nil || e["id"] == nil {
		t.Fatalf("entry = %v, want slug one with id, slug and title only", e)
	}
	query.Set("page[after]", page["next"].(string))
	second := call(t, h, http.MethodGet, entriesPath+"?"+query.Encode(), "")
	if entries, _ := second.body["entries"].([]any); len(entries) != 1 || entries[0].(map[string]any)["slug"] != "three" {
		t.Fatalf("second page = %v, want three", second.body)
	}
	bad := expectProblem(t, call(t, h, http.MethodGet, entriesPath+"?"+url.Values{"filter": {`{"views": {"gt": "x"}}`}, "sort": {"title"}}.Encode(), ""),
		http.StatusBadRequest, problem.InvalidQuery)
	if got := pointers(bad); got["/filter/views/gt"] != content.CodeInvalidValue || got["/sort/0"] != content.CodeNotSortable {
		t.Fatalf("query problem %+v", bad)
	}
	expectProblem(t, call(t, h, http.MethodGet, entriesPath+"?page%5Bsize%5D=many", ""), http.StatusBadRequest, problem.InvalidQuery)
	expectProblem(t, call(t, h, http.MethodGet, entriesPath+"?pagesize=3", ""), http.StatusBadRequest, problem.InvalidQuery)
}

func TestEntryReadsAndWritesThroughTheAPI(t *testing.T) {
	h, ids := articlesWithEntries(t)
	one := entriesPath + "/" + ids[0]
	if r := call(t, h, http.MethodGet, one+"?fields=slug", ""); r.status != http.StatusOK || r.body["slug"] != "one" || r.body["locale"] != nil {
		t.Fatalf("get = %d %v, want the slug only", r.status, r.body)
	}
	expectProblem(t, call(t, h, http.MethodGet, one+"?fields=nope", ""), http.StatusBadRequest, problem.InvalidQuery)
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/collections/pages/entries/"+ids[0], ""), http.StatusNotFound, problem.NotFound)
	expectProblem(t, call(t, h, http.MethodGet, entriesPath+"/not-a-uuid", ""), http.StatusNotFound, problem.NotFound)
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/collections/missing/entries/"+ids[0], ""), http.StatusNotFound, problem.NotFound)

	updated := call(t, h, http.MethodPut, one, `{"data": {"title": "Renamed"}}`)
	if updated.status != http.StatusOK || updated.body["slug"] != "one" || updated.body["data"].(map[string]any)["title"] != "Renamed" {
		t.Fatalf("update = %d %v, want the new title and the kept slug", updated.status, updated.body)
	}
	expectProblem(t, call(t, h, http.MethodPut, one, `{"data": {}}`), http.StatusUnprocessableEntity, problem.ValidationFailed)
	expectProblem(t, call(t, h, http.MethodPut, "/api/v1/collections/pages/entries/"+ids[0], `{"data": {"title": "Hijack"}}`), http.StatusNotFound, problem.NotFound)
	expectProblem(t, call(t, h, http.MethodDelete, "/api/v1/collections/articles", ""), http.StatusConflict, problem.Conflict)
	if r := call(t, h, http.MethodDelete, one, ""); r.status != http.StatusNoContent {
		t.Fatalf("delete = %d, want 204", r.status)
	}
	expectProblem(t, call(t, h, http.MethodDelete, one, ""), http.StatusNotFound, problem.NotFound)
}

func TestRequestIDIsInTheContext(t *testing.T) {
	var seen string
	h := api.WithRequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = api.RequestID(r.Context()) }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if len(seen) != 26 || seen != rec.Header().Get(api.RequestIDHeader) || api.RequestID(context.Background()) != "" {
		t.Fatalf("request ID %q, header %q", seen, rec.Header().Get(api.RequestIDHeader))
	}
}

// A database failure is a 500 problem carrying only the request ID: no SQL, no driver message.
func TestDatabaseFailuresAreInternalErrors(t *testing.T) {
	db := testDB(t)
	h := server.Handler(server.Config{Content: content.NewService(postgres.NewRepository(db)), Authorizer: api.AllowAll{}})
	db.Close()
	id := "/00000000-0000-0000-0000-000000000000"
	requests := []struct{ method, target, body string }{
		{http.MethodGet, "/api/v1/collections", ""},
		{http.MethodGet, "/api/v1/collections/articles", ""},
		{http.MethodPost, "/api/v1/collections", articles},
		{http.MethodPatch, "/api/v1/collections/articles", `{}`},
		{http.MethodDelete, "/api/v1/collections/articles", ""},
		{http.MethodPut, "/api/v1/collections/articles/schema", `{"based_on": 1, "schema": {}}`},
		{http.MethodGet, "/api/v1/collections/articles/entries", ""},
		{http.MethodPost, "/api/v1/collections/articles/entries", `{"slug": "x", "data": {}}`},
		{http.MethodGet, "/api/v1/collections/articles/entries" + id, ""},
		{http.MethodPut, "/api/v1/collections/articles/entries" + id, `{"data": {}}`},
		{http.MethodDelete, "/api/v1/collections/articles/entries" + id, ""},
	}
	for _, r := range requests {
		p := expectProblem(t, call(t, h, r.method, r.target, r.body), http.StatusInternalServerError, problem.Internal)
		if p.Detail != "" || len(p.Errors) != 0 {
			t.Errorf("%s %s: problem %+v, want no detail", r.method, r.target, p)
		}
	}
}

type fakePreviews struct{ err error }

func (f fakePreviews) Link(_ context.Context, e content.Entry) (api.PreviewLink, error) {
	return api.PreviewLink{Token: "tok", URL: "/preview/tok-" + e.ID, ExpiresAt: e.UpdatedAt}, f.err
}

// A preview link is made for an entry the caller may read, and for no other (ADR 0041).
func TestPreviewLinksThroughTheAPI(t *testing.T) {
	db := testDB(t)
	build := func(cfg server.Config) http.Handler {
		cfg.Content = content.NewService(postgres.NewRepository(db))
		return server.Handler(cfg)
	}
	h := build(server.Config{Authorizer: api.AllowAll{}})
	call(t, h, http.MethodPost, "/api/v1/collections", articles)
	id := call(t, h, http.MethodPost, entriesPath, `{"slug": "one", "data": {"title": "One", "views": 3}}`).body["id"].(string)
	path := entriesPath + "/" + id + "/preview"

	expectProblem(t, call(t, h, http.MethodPost, path, ""), http.StatusNotFound, problem.NotFound) // no theme
	with := build(server.Config{Authorizer: api.AllowAll{}, Previews: fakePreviews{}})
	if r := call(t, with, http.MethodPost, path, ""); r.status != http.StatusOK || r.body["url"] != "/preview/tok-"+id || r.body["token"] != nil {
		t.Errorf("preview = %d %v", r.status, r.body)
	}
	expectProblem(t, call(t, with, http.MethodPost, entriesPath+"/not-a-uuid/preview", ""), http.StatusNotFound, problem.NotFound)
	expectProblem(t, call(t, build(server.Config{Authorizer: api.AllowAll{}, Previews: fakePreviews{err: errors.New("x")}}), http.MethodPost, path, ""), http.StatusInternalServerError, problem.Internal)
	denied := build(server.Config{Authorizer: refuse{}, Previews: fakePreviews{}})
	if r := call(t, denied, http.MethodPost, path, ""); r.status != http.StatusNotFound && r.status != http.StatusForbidden {
		t.Errorf("a caller who may not read may not preview: %d", r.status)
	}
}

// F-CONT-08, ADR 0011: include lists the entries the relation paths lead to beside the page, each once;
// F-CONT-05: a collection sorts on its indexed fields.
func TestIncludeAndIndexedSortThroughTheAPI(t *testing.T) {
	h, people := peopleAndNotes(t)
	list := call(t, h, http.MethodGet, "/api/v1/collections/notes/entries?include=author&sort=slug", "")
	included, _ := list.body["included"].([]any)
	if list.status != http.StatusOK || len(included) != 1 || included[0].(map[string]any)["id"] != people[0] {
		t.Fatalf("include = %d %v, want the one author, once", list.status, list.body)
	}
	if call(t, h, http.MethodGet, "/api/v1/collections/notes/entries", "").body["included"] != nil {
		t.Fatal("a list without include carries included")
	}
	expectProblem(t, call(t, h, http.MethodGet, "/api/v1/collections/notes/entries?include=title", ""), http.StatusBadRequest, problem.InvalidQuery)
	sorted := call(t, h, http.MethodGet, "/api/v1/collections/people/entries?sort=name&fields=slug", "")
	entries, _ := sorted.body["entries"].([]any)
	if sorted.status != http.StatusOK || len(entries) != 2 || entries[0].(map[string]any)["slug"] != "ada" {
		t.Fatalf("sort on an indexed field = %d %v, want ada first", sorted.status, sorted.body)
	}
}

// peopleAndNotes serves two people (the name indexed) and two notes that both have the first as author.
func peopleAndNotes(t *testing.T) (http.Handler, []string) {
	t.Helper()
	svc := content.NewService(postgres.NewRepository(testDB(t)))
	ctx := t.Context()
	for handle, fields := range map[string][]model.Field{
		"people": {{Key: "name", Type: model.Text, Indexed: true}},
		"notes":  {{Key: "title", Type: model.Text}, {Key: "author", Type: model.Reference, To: []string{"people"}}},
	} {
		schema, err := svc.CompileModel(ctx, model.Model{Blueprints: []model.Blueprint{{Key: "k", Fields: fields}}})
		if err == nil {
			_, err = svc.CreateCollection(ctx, content.Collection{Handle: handle, Name: handle}, schema)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	var people []string
	for _, name := range []string{"Zed", "Ada"} {
		e, err := svc.CreateEntry(ctx, content.Entry{Collection: "people", Slug: strings.ToLower(name), Data: []byte(`{"name": "` + name + `"}`)})
		if err != nil {
			t.Fatal(err)
		}
		people = append(people, e.ID)
	}
	for _, slug := range []string{"one", "two"} {
		if _, err := svc.CreateEntry(ctx, content.Entry{Collection: "notes", Slug: slug, Data: []byte(`{"title": "N", "author": "` + people[0] + `"}`)}); err != nil {
			t.Fatal(err)
		}
	}
	return server.Handler(server.Config{Authorizer: api.AllowAll{}, Content: svc}), people
}

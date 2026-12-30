package entrycapability_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/blocks"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/entrycapability"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/render/markdown"
)

// Spec: F-IA-02, F-IA-03, F-IA-06, ADR-0045.

const articleSchema = `{"type":"object","additionalProperties":false,"required":["title"],"properties":{
	"title":{"type":"string","maxLength":40},
	"body":{"type":"object"},
	"notes":{"type":"string","enum":["secret","other"]},
	"source":{"type":"string"}}}`

const doc = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hello readers"}]}]}`

type fixture struct {
	t       *testing.T
	service *content.Service
	catalog *entrycapability.Catalog
	db      *database.Pool
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	registry, err := blocks.Core()
	if err != nil {
		t.Fatal(err)
	}
	service := content.NewService(postgres.NewRepository(db))
	f := &fixture{t: t, db: db, service: service, catalog: &entrycapability.Catalog{Content: service, Markdown: markdown.Writer{Blocks: registry}}}
	f.collection("blog-posts", "Blog posts", articleSchema)
	f.collection("pages", "Pages", `{"type":"object"}`)
	return f
}

func (f *fixture) collection(handle, name, schema string) {
	f.t.Helper()
	_, err := f.service.CreateCollection(f.t.Context(), content.Collection{Handle: handle, Name: name}, json.RawMessage(schema))
	if err != nil {
		f.t.Fatal(err)
	}
}

// as returns a context whose caller holds a role.
func (f *fixture) as(role permission.Role) context.Context {
	return auth.WithPrincipal(f.t.Context(), auth.UserPrincipal("u1", permission.Compile(role)))
}

func admin() permission.Role { return permission.Role{Unrestricted: true} }

func grants(collection string, actions ...capability.Action) []permission.Grant {
	out := make([]permission.Grant, len(actions))
	for i, a := range actions {
		out[i] = permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: collection, Action: a}, Scope: permission.All}
	}
	return out
}

// restricted may read and write blog posts, but neither sees their notes nor writes their source.
func restricted() permission.Role {
	return permission.Role{
		Grants: grants("blog-posts", capability.Read, capability.Create, capability.Update),
		FieldRules: []permission.FieldRule{
			{Collection: "blog-posts", Field: "notes", Access: permission.Hidden},
			{Collection: "blog-posts", Field: "source", Access: permission.ReadOnly},
		},
	}
}

func (f *fixture) invoke(ctx context.Context, id, input string) (map[string]any, error) {
	f.t.Helper()
	registry, err := f.catalog.Registry(ctx)
	if err != nil {
		return nil, err
	}
	p, ok := auth.PrincipalFrom(ctx)
	authz := auth.Authorizer()
	if ok {
		authz = p
	}
	raw, err := registry.Invoke(ctx, capability.MCP, authz, id, json.RawMessage(input))
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		f.t.Fatal(err)
	}
	return out, nil
}

func (f *fixture) must(ctx context.Context, id, input string) map[string]any {
	f.t.Helper()
	out, err := f.invoke(ctx, id, input)
	if err != nil {
		f.t.Fatalf("%s: %v", id, err)
	}
	return out
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// The tools follow the collections: generated per collection, never written by hand (F-IA-06).
func TestRegistryFollowsTheCollections(t *testing.T) {
	f := newFixture(t)
	ids := func() string {
		registry, err := f.catalog.Registry(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range registry.ExposedTo(capability.MCP) {
			out = append(out, c.ID())
		}
		return strings.Join(out, " ")
	}
	want := "blogPosts.createDraft blogPosts.get blogPosts.list blogPosts.updateDraft " +
		"pages.createDraft pages.get pages.list pages.updateDraft site.listCollections"
	if got := ids(); got != want {
		t.Fatalf("ids = %q, want %q", got, want)
	}
	first, _ := f.catalog.Registry(t.Context())
	if again, _ := f.catalog.Registry(t.Context()); again != first {
		t.Error("an unchanged site rebuilt its registry")
	}
	// Two handles with the same camelCase form, and one no permission can name: left out, the rest stays.
	f.collection("blogposts", "Other", `{"type":"object"}`)
	f.collection("blog-Posts"[:4]+"-posts-2", "Two", `{"type":"object"}`)
	f.collection("2024", "Year", `{"type":"object"}`)
	f.collection("blog-posts2", "Collides", `{"type":"object"}`)
	got := ids()
	if strings.Contains(got, "2024.") || !strings.Contains(got, "blogposts.get") || strings.Count(got, "blogPosts2.get") != 1 {
		t.Fatalf("ids = %q", got)
	}
}

func TestEmptySiteHasNoTool(t *testing.T) {
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	catalog := &entrycapability.Catalog{Content: content.NewService(postgres.NewRepository(db))}
	registry, err := catalog.Registry(t.Context())
	if err != nil || len(registry.All()) != 0 {
		t.Fatalf("registry = %v, %v", registry.All(), err)
	}
	db.Close()
	if _, err := catalog.Registry(t.Context()); err == nil {
		t.Fatal("a registry without a database")
	}
}

// F-IA-02, F-IA-03: a draft is created, listed, read with its Markdown, and changed.
func TestDraftLifecycle(t *testing.T) {
	f := newFixture(t)
	ctx := f.as(admin())
	created := f.must(ctx, "blogPosts.createDraft", `{"slug":"hello","data":{"title":"Hello","body":`+doc+`,"notes":"secret"}}`)
	if created["status"] != "draft" || created["title"] != "Hello" || created["locale"] != "en" {
		t.Fatalf("created = %v", created)
	}
	id := created["id"].(string)
	page := f.must(ctx, "blogPosts.list", `{"pageSize":1,"sort":"slug","locale":"en"}`)
	if got := asJSON(t, page); !strings.Contains(got, id) || strings.Contains(got, "Hello readers") {
		t.Fatalf("list = %s", got)
	}
	read := f.must(ctx, "blogPosts.get", `{"id":"`+id+`"}`)
	if read["markdown"] != "Hello readers" {
		t.Fatalf("markdown = %q", read["markdown"])
	}
	updated := f.must(ctx, "blogPosts.updateDraft",
		`{"id":"`+id+`","updatedAt":"`+read["updatedAt"].(string)+`","slug":"hello-again","data":{"title":"Again","body":null}}`)
	if updated["status"] != "draft" || updated["slug"] != "hello-again" {
		t.Fatalf("updated = %v", updated)
	}
	after := f.must(ctx, "blogPosts.get", `{"id":"`+id+`"}`)
	if got := asJSON(t, after["data"]); got != `{"notes":"secret","title":"Again"}` {
		t.Fatalf("data = %s: the merge keeps absent fields and removes null ones", got)
	}
	// The stale updatedAt is refused.
	_, err := f.invoke(ctx, "blogPosts.updateDraft", `{"id":"`+id+`","updatedAt":"`+read["updatedAt"].(string)+`","data":{}}`)
	wantProblem(t, err, problem.Conflict)
}

func wantProblem(t *testing.T, err error, code string) {
	t.Helper()
	var p *problem.Problem
	if !errors.As(err, &p) || p.Code != code {
		t.Fatalf("err = %v, want a %s problem", err, code)
	}
}

// ADR 0013: field rules apply to what leaves and to what comes in.
func TestFieldRules(t *testing.T) {
	f := newFixture(t)
	full, limited := f.as(admin()), f.as(restricted())
	id := f.must(full, "blogPosts.createDraft",
		`{"slug":"a","data":{"title":"A","notes":"secret","source":"wire"}}`)["id"].(string)

	read := f.must(limited, "blogPosts.get", `{"id":"`+id+`"}`)
	if got := asJSON(t, read["data"]); got != `{"source":"wire","title":"A"}` {
		t.Fatalf("data = %s", got)
	}
	listed := asJSON(t, f.must(limited, "site.listCollections", `{}`))
	if strings.Contains(listed, "notes") || strings.Contains(listed, "secret") || !strings.Contains(listed, `"readOnlyFields":["source"]`) ||
		!strings.Contains(listed, `"required":["title"]`) || strings.Contains(listed, `"handle":"pages"`) {
		t.Fatalf("collections = %s", listed)
	}
	for _, input := range []string{`{"title":"B","notes":"other"}`, `{"title":"B","source":"x"}`} {
		_, err := f.invoke(limited, "blogPosts.createDraft", `{"slug":"b","data":`+input+`}`)
		wantProblem(t, err, problem.Forbidden)
		_, err = f.invoke(limited, "blogPosts.updateDraft",
			`{"id":"`+id+`","updatedAt":"`+read["updatedAt"].(string)+`","data":`+input+`}`)
		wantProblem(t, err, problem.Forbidden)
	}
	// An update keeps the hidden field the caller never saw.
	f.must(limited, "blogPosts.updateDraft", `{"id":"`+id+`","updatedAt":"`+read["updatedAt"].(string)+`","data":{"title":"B"}}`)
	if got := asJSON(t, f.must(full, "blogPosts.get", `{"id":"`+id+`"}`)["data"]); got != `{"notes":"secret","source":"wire","title":"B"}` {
		t.Fatalf("data = %s", got)
	}
	// A hidden title is not in summaries.
	blind := restricted()
	blind.FieldRules = []permission.FieldRule{{Collection: "blog-posts", Field: "title", Access: permission.Hidden}}
	if got := asJSON(t, f.must(f.as(blind), "blogPosts.list", `{}`)); strings.Contains(got, `"title"`) {
		t.Fatalf("list = %s", got)
	}
}

// A validation failure never describes a hidden field.
func TestValidationErrorsHideHiddenFields(t *testing.T) {
	f := newFixture(t)
	full, limited := f.as(admin()), f.as(restricted())
	id := f.must(full, "blogPosts.createDraft", `{"slug":"a","data":{"title":"A","notes":"secret"}}`)["id"].(string)
	// The stored hidden value no longer matches a revised schema.
	revised := strings.Replace(articleSchema, `"enum":["secret","other"]`, `"enum":["other"]`, 1)
	tighten(t, f.db, "blog-posts", 1, revised)
	read := f.must(limited, "blogPosts.get", `{"id":"`+id+`"}`)
	_, err := f.invoke(limited, "blogPosts.updateDraft",
		`{"id":"`+id+`","updatedAt":"`+read["updatedAt"].(string)+`","data":{"title":"`+strings.Repeat("x", 41)+`"}}`)
	got := asJSON(t, problem.From(err))
	if strings.Contains(got, "notes") || strings.Contains(got, "secret") || !strings.Contains(got, "/data/title") ||
		!strings.Contains(got, "does not match") {
		t.Fatalf("problem = %s", got)
	}
	// Creating: a missing required field the caller may see is still named.
	_, err = f.invoke(limited, "blogPosts.createDraft", `{"slug":"c","data":{}}`)
	if got := asJSON(t, problem.From(err)); !strings.Contains(got, "/data/title") {
		t.Fatalf("problem = %s", got)
	}
}

// The handlers refuse on their own what the registry's one permission does not cover.
func TestRefusals(t *testing.T) {
	f := newFixture(t)
	id := f.must(f.as(admin()), "blogPosts.createDraft", `{"slug":"a","data":{"title":"A"}}`)["id"].(string)
	at := `"updatedAt":"2000-01-01T00:00:00Z"`

	writer := permission.Role{Grants: grants("blog-posts", capability.Update)}
	_, err := f.invoke(f.as(writer), "blogPosts.updateDraft", `{"id":"`+id+`",`+at+`,"data":{}}`)
	if !errors.Is(err, capability.ErrForbidden) {
		t.Errorf("update without read: %v", err)
	}
	_, err = f.invoke(f.as(admin()), "blogPosts.updateDraft", `{"id":"`+id+`","updatedAt":"yesterday","data":{}}`)
	if !errors.Is(err, capability.ErrInvalidInput) || !strings.Contains(err.Error(), "/updatedAt") {
		t.Errorf("bad updatedAt: %v", err)
	}
	// An entry is only reached through its own collection.
	for _, call := range []string{"pages.get", "pages.updateDraft"} {
		input := `{"id":"` + id + `"}`
		if call == "pages.updateDraft" {
			input = `{"id":"` + id + `",` + at + `,"data":{}}`
		}
		if _, err := f.invoke(f.as(admin()), call, input); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("%s of another collection: %v", call, err)
		}
	}
	for _, call := range [][2]string{
		{"site.listCollections", `{}`}, {"blogPosts.list", `{}`}, {"blogPosts.get", `{"id":"x"}`},
		{"blogPosts.createDraft", `{"slug":"z","data":{}}`}, {"blogPosts.updateDraft", `{"id":"x",` + at + `,"data":{}}`},
	} {
		if _, err := f.invoke(t.Context(), call[0], call[1]); !errors.Is(err, capability.ErrForbidden) {
			t.Errorf("%s without a caller: %v", call[0], err)
		}
	}
	for _, call := range [][2]string{
		{"blogPosts.list", `{"sort":"title"}`},
		{"blogPosts.createDraft", `{"slug":"Not A Slug","data":{"title":"x"}}`},
		{"blogPosts.updateDraft", `{"id":"` + id + `",` + at + `,"data":{},"status":"published"}`},
		{"blogPosts.createDraft", `{"slug":"z","data":{"title":"x"},"status":"published"}`},
	} {
		if _, err := f.invoke(f.as(admin()), call[0], call[1]); err == nil {
			t.Errorf("%s %s accepted", call[0], call[1])
		}
	}
}

// ADR 0013, ADR 0045: an own scope reaches the caller's entries and no other, whatever surface calls:
// the principal alone authorizes here, as it would for an agent.
func TestOwnScopeReachesOwnEntriesOnly(t *testing.T) {
	f := newFixture(t)
	foreign := f.must(f.as(admin()), "blogPosts.createDraft", `{"slug":"a","data":{"title":"A"}}`)
	own := permission.Role{Grants: grants("blog-posts", capability.Read, capability.Create, capability.Update)}
	for i := range own.Grants {
		own.Grants[i].Scope = permission.Own
	}
	ctx := auth.WithPrincipal(t.Context(), auth.UserPrincipal("u2", permission.Compile(own)))
	mine := f.must(ctx, "blogPosts.createDraft", `{"slug":"b","data":{"title":"B"}}`)
	id, at := foreign["id"].(string), foreign["updatedAt"].(string)
	for call, args := range map[string]string{
		"blogPosts.get":         `{"id":"` + id + `"}`,
		"blogPosts.updateDraft": `{"id":"` + id + `","updatedAt":"` + at + `","data":{"title":"taken"}}`,
	} {
		if _, err := f.invoke(ctx, call, args); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("%s of another author's entry: %v", call, err)
		}
	}
	list := asJSON(t, f.must(ctx, "blogPosts.list", `{}`))
	if !strings.Contains(list, mine["id"].(string)) || strings.Contains(list, id) {
		t.Errorf("list = %s", list)
	}
	f.must(ctx, "blogPosts.updateDraft", `{"id":"`+mine["id"].(string)+`","updatedAt":"`+mine["updatedAt"].(string)+`","data":{"title":"C"}}`)
}

// tighten publishes a schema the stored entries need not fit, as a site could before F-CONT-09 was
// enforced.
func tighten(t *testing.T, db *database.Pool, collection string, basedOn int, schema string) {
	t.Helper()
	_, err := postgres.NewRepository(db).ApplySchema(t.Context(), []content.SchemaChange{{
		Kind: content.CollectionDefinition, Handle: collection, BasedOn: basedOn, Schema: json.RawMessage(schema),
		Event: audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "test"}, Action: "schema.update"},
	}}, func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
}

// ADR 0100: the actions of the modules join the registry as they come and go; an action of the core keeps
// its name.
func TestTheActionsOfModulesJoinTheRegistry(t *testing.T) {
	f := newFixture(t)
	const schema = `{"type":"object"}`
	action := func(id string) capability.Definition {
		return capability.New[struct{}, struct{}](id, "settings.manage").Title("Of a module").Description("Of a module.").Input(schema).Output(schema).
			Expose(capability.Palette).Handle(func(context.Context, struct{}) (struct{}, error) { return struct{}{}, nil })
	}
	var key string
	var actions []capability.Definition
	f.catalog.Modules = func() (string, []capability.Definition) { return key, actions }
	has := func(id string) (*capability.Capability, bool) {
		t.Helper()
		registry, err := f.catalog.Registry(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return registry.Lookup(id)
	}
	if _, found := has("reports.build"); found {
		t.Error("an action nobody provides")
	}
	key, actions = "one", []capability.Definition{action("reports.build"), action("pages.list")}
	if _, found := has("reports.build"); !found {
		t.Error("the module's action is missing")
	}
	if c, found := has("pages.list"); !found || c.Title() == "Of a module" {
		t.Errorf("a module took the name of an action of the core: %v", c)
	}
	key, actions = "", nil
	if _, found := has("reports.build"); found {
		t.Error("the action stays after its module")
	}
}

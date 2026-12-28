package entrycapability_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/entrycapability"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/problem"
)

// Spec: F-IA-03, F-MED-05, F-CONT-06, ADR-0074.

// withMedia gives the catalog a media library with a photo whose rights have ended and a document.
func withMedia(t *testing.T, f *fixture) (photo, document string, repo *media.MemoryRepository) {
	t.Helper()
	repo = media.NewMemoryRepository()
	service, err := media.NewService(repo, nil, media.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	ended := time.Now().AddDate(0, 0, -2)
	a, err := repo.Create(t.Context(), media.Asset{Filename: "harbour.jpg", Library: media.DefaultLibrary, MIMEType: "image/jpeg", Size: 9,
		Width: 40, Height: 30, Alt: "A harbour", SHA256: "one", StorageKey: "ab/secret-key.jpg", UploadedBy: "u9", ExpiresOn: &ended,
		Data: json.RawMessage(`{"place":"Brest"}`)}, audit.Event{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := repo.Create(t.Context(), media.Asset{Filename: "terms.pdf", Library: media.DefaultLibrary, MIMEType: "application/pdf", Size: 5, SHA256: "two"}, audit.Event{})
	if err != nil {
		t.Fatal(err)
	}
	f.catalog.Media = service
	return a.ID, b.ID, repo
}

func reads(scope permission.Scope, collections ...string) permission.Role {
	r := permission.Role{Grants: []permission.Grant{{Permission: capability.Permission{Resource: "assets", Action: capability.Read}, Scope: scope}}}
	for _, c := range collections {
		r.Grants = append(r.Grants, grants(c, capability.Read)...)
	}
	return r
}

func TestMediaIsReadThroughTheRegistry(t *testing.T) {
	f := newFixture(t)
	photo, document, repo := withMedia(t, f)
	repo.Used = map[string][]media.Usage{photo: {
		{Collection: "blog-posts", EntryID: "e1", Slug: "a", Title: "A", Published: true}, {Collection: "pages", EntryID: "e2", Slug: "b", Title: "Private"}}}
	ctx := f.as(reads(permission.All, "blog-posts"))

	all := asJSON(t, f.must(ctx, "site.listMedia", `{}`))
	if !strings.Contains(all, photo) || !strings.Contains(all, document) || strings.Contains(all, "secret-key") || strings.Contains(all, "u9") || strings.Contains(all, "Brest") {
		t.Fatalf("files = %s", all)
	}
	found := asJSON(t, f.must(ctx, "site.listMedia", `{"search":"harbour","kind":"image","library":"default"}`))
	if !strings.Contains(found, photo) || strings.Contains(found, document) || !strings.Contains(found, `"rights":"expired"`) {
		t.Fatalf("found = %s", found)
	}
	first := f.must(ctx, "site.listMedia", `{"pageSize":1}`)
	second := asJSON(t, f.must(ctx, "site.listMedia", `{"pageSize":1,"after":"`+first["next"].(string)+`"}`))
	if !strings.Contains(asJSON(t, first), document) || !strings.Contains(second, photo) {
		t.Fatalf("pages = %v, %s", first, second)
	}
	read := asJSON(t, f.must(ctx, "site.getMedia", `{"id":"`+photo+`"}`))
	if !strings.Contains(read, `"data":{"place":"Brest"}`) || !strings.Contains(read, `"alt":"A harbour"`) {
		t.Fatalf("file = %s", read)
	}
	usages := asJSON(t, f.must(ctx, "site.listMediaUsages", `{"id":"`+photo+`"}`))
	if usages != `{"entries":[{"collection":"blog-posts","id":"e1","published":true,"slug":"a","title":"A"}],"others":1}` {
		t.Fatalf("usages = %s", usages)
	}
	if got := asJSON(t, f.must(ctx, "site.listMediaLibraries", `{}`)); !strings.Contains(got, `"handle":"default"`) {
		t.Fatalf("libraries = %s", got)
	}
}

// ADR 0013: the permission is assets.read; a scope over the caller's own files neither lists nor reads others.
func TestMediaRefusals(t *testing.T) {
	f := newFixture(t)
	photo, _, repo := withMedia(t, f)
	calls := map[string]string{"site.listMedia": `{}`, "site.getMedia": `{"id":"` + photo + `"}`,
		"site.listMediaUsages": `{"id":"` + photo + `"}`, "site.listMediaLibraries": `{}`}
	registry, err := f.catalog.Registry(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for id, args := range calls {
		for name, role := range map[string]permission.Role{"no grant": restricted(), "own files": reads(permission.Own)} {
			if _, err := f.invoke(f.as(role), id, args); !errors.Is(err, capability.ErrForbidden) {
				t.Errorf("%s with %s: %v", id, name, err)
			}
		}
		// The media service takes a call without a caller for the process itself: the handler refuses it.
		if _, err := registry.Invoke(t.Context(), capability.MCP, allowAll{}, id, json.RawMessage(args)); !errors.Is(err, capability.ErrForbidden) {
			t.Errorf("%s without a caller: %v", id, err)
		}
	}
	ctx := f.as(admin())
	_, err = f.invoke(ctx, "site.getMedia", `{"id":"nope"}`)
	wantProblem(t, err, problem.NotFound)
	_, err = f.invoke(ctx, "site.listMedia", `{"after":"nope"}`)
	wantProblem(t, err, problem.ValidationFailed)
	f.catalog.Media = down{f.catalog.Media}
	if _, err = f.invoke(ctx, "site.listMediaLibraries", `{}`); !errors.Is(err, errDown) {
		t.Errorf("a failing library: %v", err)
	}
	if len(repo.Events) != 2 {
		t.Errorf("a read wrote to the library: %v", repo.Events)
	}
}

type down struct{ entrycapability.Media }

func (down) Libraries(context.Context) ([]media.Library, error) { return nil, errDown }

// A file goes live as soon as it is described (ADR 0074): nothing that writes one is exposed, and a
// collection called "media" does not collide with the library.
func TestNoCapabilityWritesMedia(t *testing.T) {
	f := newFixture(t)
	withMedia(t, f)
	f.collection("media", "Media", `{"type":"object"}`)
	registry, err := f.catalog.Registry(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	about := 0
	for _, c := range registry.All() {
		if c.Permission().Resource == "assets" {
			about++
			if !c.Permission().ReadOnly() {
				t.Errorf("%s writes to the media library", c.ID())
			}
		}
	}
	if _, ok := registry.Lookup("media.list"); !ok || about != 4 {
		t.Errorf("media.list = %v, %d capabilities on files", ok, about)
	}
}

// F-CONT-06: terms come in the order and the tree of the site, and a term says what uses it.
func TestTermsAndWhatUsesThem(t *testing.T) {
	f := newFixture(t)
	source := func(key, fields string) string {
		return `{"blueprints":[{"key":"` + key + `","name":"Default","fields":[{"key":"title","label":"Title","type":"text"},` + fields + `]}]}`
	}
	f.modelled(content.Collection{Handle: "topics", Name: "Topics", Classification: true, Sort: content.SortAsTree},
		source("term", `{"key":"parent","label":"Parent","type":"reference","to":["topics"]}`))
	f.modelled(content.Collection{Handle: "talks", Name: "Talks"},
		source("talk", `{"key":"topic","label":"Topic","type":"reference","to":["topics"]}`))
	ctx := f.as(admin())
	news := f.must(ctx, "topics.createDraft", `{"slug":"news","data":{"title":"News"}}`)["id"].(string)
	local := f.must(ctx, "topics.createDraft", `{"slug":"local","data":{"title":"Local","parent":"`+news+`"}}`)["id"].(string)
	f.must(ctx, "talks.createDraft", `{"slug":"go","data":{"title":"Go","topic":"`+local+`"}}`)

	listed := asJSON(t, f.must(ctx, "topics.list", `{}`))
	if !strings.Contains(listed, `"parent":"`+news+`"`) || strings.Index(listed, `"news"`) > strings.Index(listed, `"local"`) {
		t.Errorf("terms = %s", listed)
	}
	if got := asJSON(t, f.must(ctx, "site.listCollections", `{}`)); strings.Count(got, `"classification":true`) != 1 {
		t.Errorf("collections = %s", got)
	}
	used := asJSON(t, f.must(ctx, "topics.listUsages", `{"id":"`+local+`"}`))
	if !strings.Contains(used, `"slug":"go"`) || !strings.Contains(used, `"others":0`) {
		t.Errorf("usages = %s", used)
	}
	// An entry of a collection the caller may not read is only counted; a hidden parent is not told.
	limited := permission.Role{Grants: grants("topics", capability.Read), FieldRules: []permission.FieldRule{{Collection: "topics", Field: "parent", Access: permission.Hidden}}}
	used = asJSON(t, f.must(f.as(limited), "topics.listUsages", `{"id":"`+local+`"}`))
	if used != `{"entries":[],"others":1}` {
		t.Errorf("usages = %s", used)
	}
	if listed := asJSON(t, f.must(f.as(limited), "topics.list", `{}`)); strings.Contains(listed, "parent") {
		t.Errorf("terms = %s", listed)
	}
	if _, err := f.invoke(ctx, "topics.listUsages", `{"id":"nope"}`); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("usages of no term: %v", err)
	}
	registry, err := f.catalog.Registry(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Invoke(t.Context(), capability.MCP, allowAll{}, "topics.listUsages", json.RawMessage(`{"id":"x"}`)); !errors.Is(err, capability.ErrForbidden) {
		t.Errorf("usages without a caller: %v", err)
	}
	if _, ok := registry.Lookup("talks.listUsages"); ok {
		t.Error("a collection of content has the capability of a classification")
	}
}

// modelled creates a collection from a content model.
func (f *fixture) modelled(c content.Collection, source string) {
	f.t.Helper()
	var m model.Model
	if err := json.Unmarshal([]byte(source), &m); err != nil {
		f.t.Fatal(err)
	}
	schema, err := f.service.CompileModel(f.t.Context(), m)
	if err == nil {
		_, err = f.service.CreateCollection(f.t.Context(), c, schema)
	}
	if err != nil {
		f.t.Fatal(err)
	}
}

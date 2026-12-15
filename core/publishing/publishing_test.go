package publishing_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/publishing"
)

const collection = "press-releases"

var errGuard = errors.New("refused by the guard")

// guard refuses data that mentions "forbidden".
func guard(_ context.Context, _, next json.RawMessage) error {
	if string(next) == `{"forbidden": true}` {
		return errGuard
	}
	return nil
}

func setup(t *testing.T) (*capability.Registry, *content.Service, content.Entry) {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	service := content.NewService(postgres.NewRepository(db))
	if _, err := service.CreateCollection(t.Context(), content.Collection{Handle: collection, Name: "Press"}, json.RawMessage(`{"type": "object"}`)); err != nil {
		t.Fatal(err)
	}
	e, err := service.CreateEntry(t.Context(), content.Entry{Collection: collection, Slug: "a", Data: json.RawMessage(`{"title": "One"}`)})
	if err != nil {
		t.Fatal(err)
	}
	registry := capability.NewRegistry()
	if err := publishing.Register(registry, service, collection, guard); err != nil {
		t.Fatalf("Register() = %v", err)
	}
	if err := publishing.Register(registry, service, collection, nil); !errors.Is(err, capability.ErrDuplicate) {
		t.Fatalf("second Register() = %v", err)
	}
	return registry, service, e
}

// F-EDIT-03, F-IA-06, ADR 0016: nothing that changes what is online reaches MCP or agents, nor what
// would make an entry in review or archived writable again.
func TestPublishingIsNeverExposedToAgents(t *testing.T) {
	registry, _, _ := setup(t)
	for _, surface := range []capability.Surface{capability.MCP, capability.Agents} {
		var got []string
		for _, c := range registry.ExposedTo(surface) {
			got = append(got, c.ID())
		}
		want := []string{"pressReleases.compareRevisions", "pressReleases.listRevisions", "pressReleases.submit"}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", surface, got, want)
		}
	}
}

func TestInvokingTheWorkflow(t *testing.T) {
	registry, service, e := setup(t)
	invoke := func(ctx context.Context, name, input string) (map[string]any, error) {
		out, err := registry.Invoke(ctx, capability.API, auth.Authorizer(), "pressReleases."+name, json.RawMessage(input))
		var m map[string]any
		_ = json.Unmarshal(out, &m)
		return m, err
	}
	role := permission.Role{Handle: "r", Name: "R"}
	for _, a := range []capability.Action{capability.Read, capability.Update, capability.Publish} {
		role.Grants = append(role.Grants, permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: collection, Action: a}, Scope: permission.All})
	}
	ctx := auth.WithPrincipal(t.Context(), auth.UserPrincipal("editor", permission.Compile(role)))
	id := `"id": "` + e.ID + `"`
	for _, step := range []struct{ name, input, status string }{
		{"submit", `{` + id + `}`, content.InReview},
		{"returnToDraft", `{` + id + `}`, content.Draft},
		{"publish", `{` + id + `, "revision": 1}`, content.Published},
		{"unpublish", `{` + id + `, "unpublish_at": "2999-01-01T00:00:00Z"}`, content.Published},
		{"cancelSchedule", `{` + id + `}`, content.Published},
		{"unpublish", `{` + id + `}`, content.Draft},
		{"schedule", `{` + id + `, "revision": 1, "publish_at": "2999-01-01T00:00:00Z"}`, content.Scheduled},
		{"archive", `{` + id + `}`, content.Archived},
		{"unarchive", `{` + id + `}`, content.Draft},
		{"restoreRevision", `{` + id + `, "revision": 1}`, content.Draft},
	} {
		out, err := invoke(ctx, step.name, step.input)
		if err != nil || out["status"] != step.status {
			t.Fatalf("%s = %v, %v; want status %s", step.name, out, err, step.status)
		}
	}
	checkRevisionCapabilities(t, ctx, invoke, id)
	if _, err := invoke(ctx, "publish", `{`+id+`}`); !errors.Is(err, capability.ErrInvalidInput) {
		t.Fatalf("publish without the approved revision = %v", err)
	}
	if _, err := invoke(t.Context(), "publish", `{`+id+`, "revision": 1}`); !errors.Is(err, capability.ErrForbidden) {
		t.Fatalf("anonymous publish = %v", err)
	}
	if _, err := invoke(ctx, "schedule", `{`+id+`}`); !errors.Is(err, capability.ErrInvalidInput) {
		t.Fatalf("schedule without a date = %v", err)
	}
	if got, _ := service.Entry(t.Context(), collection, e.ID); got.Live() {
		t.Fatalf("refused calls changed the entry: %+v", got)
	}
}

type invoker func(ctx context.Context, name, input string) (map[string]any, error)

func checkRevisionCapabilities(t *testing.T, ctx context.Context, invoke invoker, id string) {
	t.Helper()
	if out, err := invoke(ctx, "listRevisions", `{`+id+`}`); err != nil || len(out["revisions"].([]any)) != 2 {
		t.Fatalf("listRevisions = %v, %v", out, err)
	}
	if out, err := invoke(ctx, "autosave", `{`+id+`, "data": {"title": "Two"}}`); err != nil || out["number"] != 3.0 {
		t.Fatalf("autosave = %v, %v", out, err)
	}
	if out, err := invoke(ctx, "compareRevisions", `{`+id+`, "revision": 3}`); err != nil || len(out["changes"].([]any)) != 1 {
		t.Fatalf("compareRevisions = %v, %v", out, err)
	}
	if _, err := invoke(ctx, "autosave", `{`+id+`, "data": {"forbidden": true}}`); !errors.Is(err, errGuard) {
		t.Fatalf("autosave past the guard = %v", err)
	}
	if _, err := invoke(ctx, "autosave", `{"id": "nope", "data": {}}`); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("autosave of an unknown entry = %v", err)
	}
}

// F-CONT-01: placing entries is a capability of the API, not of MCP or agents (the order of a site is an
// editorial choice), for the collections sorted by hand or as a tree.
func TestReorderingEntries(t *testing.T) {
	registry, service, e := setup(t)
	ctx := t.Context()
	if _, err := service.UpdateCollection(ctx, content.Collection{Handle: collection, Name: "Press", Sort: content.SortManual}); err != nil {
		t.Fatal(err)
	}
	other, err := service.CreateEntry(ctx, content.Entry{Collection: collection, Slug: "b", Data: json.RawMessage(`{"title": "Two"}`)})
	if err != nil {
		t.Fatal(err)
	}
	role := permission.Role{Handle: "r", Name: "R", Grants: []permission.Grant{
		{Permission: capability.Permission{Resource: "entries", Qualifier: collection, Action: capability.Update}, Scope: permission.All}}}
	editor := auth.WithPrincipal(ctx, auth.UserPrincipal("editor", permission.Compile(role)))
	input := `{"ids": ["` + other.ID + `", "` + e.ID + `"]}`
	out, err := registry.Invoke(editor, capability.API, auth.Authorizer(), "pressReleases.reorder", json.RawMessage(input))
	if err != nil || string(out) != `{"entries":2}` {
		t.Fatalf("reorder = %s, %v", out, err)
	}
	page, _ := service.Entries(ctx, collection, content.QueryParams{})
	if len(page.Entries) != 2 || page.Entries[0].ID != other.ID {
		t.Fatalf("order after reorder = %v, want the second entry first", page.Entries)
	}
	if _, err := registry.Invoke(editor, capability.API, auth.Authorizer(), "pressReleases.reorder", json.RawMessage(`{"ids": []}`)); !errors.Is(err, capability.ErrInvalidInput) {
		t.Fatalf("reorder of nothing = %v", err)
	}
	if _, err := registry.Invoke(ctx, capability.API, auth.Authorizer(), "pressReleases.reorder", json.RawMessage(input)); !errors.Is(err, capability.ErrForbidden) {
		t.Fatalf("anonymous reorder = %v", err)
	}
	for _, surface := range []capability.Surface{capability.MCP, capability.Agents, capability.Palette} {
		for _, c := range registry.ExposedTo(surface) {
			if c.ID() == "pressReleases.reorder" {
				t.Errorf("reorder is exposed to %s", surface)
			}
		}
	}
}

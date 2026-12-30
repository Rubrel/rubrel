package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/permission"
)

// Integration tests of the PostgreSQL repository (F-CONT-01, F-CONT-09). They need
// RUBREL_TEST_DATABASE_URL (see db_test.go).

var emptySchema = json.RawMessage(`{"type": "object"}`)

func newCollection(t *testing.T, repo *Repository, handle string) content.Collection {
	t.Helper()
	c, err := repo.CreateCollection(t.Context(), content.Collection{
		Handle: handle, Name: "Name of " + handle, URLPattern: "/" + handle + "/{slug}", Icon: "file-text", Sort: content.SortManual,
	}, emptySchema, nil, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "test"}, Action: "collection.create"})
	if err != nil {
		t.Fatalf("CreateCollection(%q) = %v", handle, err)
	}
	return c
}

func newEntry(t *testing.T, repo *Repository, collection, slug string) content.Entry {
	t.Helper()
	e, err := repo.CreateEntry(t.Context(), content.Entry{
		Collection: collection, SchemaVersion: 1, Slug: slug, Locale: "en", Data: json.RawMessage(`{"title": "` + slug + `"}`),
	}, ev())
	if err != nil {
		t.Fatalf("CreateEntry(%q) = %v", slug, err)
	}
	return e
}

// ev is the audit line of a write made by a test.
func ev() audit.Event {
	return audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "test"}, Action: "test"}
}

func wantErr(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("%s error = %v, want %v", what, err, want)
	}
}

func TestCollectionsAreStoredWithTheirSettings(t *testing.T) {
	repo := NewRepository(testDB(t))
	ctx := t.Context()
	created := newCollection(t, repo, "pages")
	newCollection(t, repo, "articles")

	got, err := repo.Collection(ctx, "pages")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Name of pages" || got.URLPattern != "/pages/{slug}" || got.Icon != "file-text" ||
		got.Sort != content.SortManual || got.SchemaVersion != 1 || !got.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("Collection() = %+v, want the stored settings at schema version 1", got)
	}
	all, err := repo.Collections(ctx)
	if err != nil || len(all) != 2 || all[0].Handle != "articles" {
		t.Fatalf("Collections() = %+v, %v; want articles then pages", all, err)
	}

	_, err = repo.CreateCollection(ctx, content.Collection{Handle: "pages", Name: "Again", Sort: content.SortByDate}, emptySchema, nil, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "test"}, Action: "collection.create"})
	wantErr(t, "duplicate handle", err, content.ErrConflict)
	_, err = repo.Collection(ctx, "missing")
	wantErr(t, "unknown collection", err, content.ErrNotFound)
}

func TestSchemaRevisionsAreAppendOnly(t *testing.T) {
	repo := NewRepository(testDB(t))
	ctx := t.Context()
	newCollection(t, repo, "articles")
	v2 := json.RawMessage(`{"type": "object", "required": ["title"]}`)

	rev, err := revise(repo, "articles", 1, v2)
	if err != nil || rev.Version != 2 {
		t.Fatalf("AddSchemaRevision() = %+v, %v; want version 2", rev, err)
	}
	_, err = revise(repo, "articles", 1, v2)
	wantErr(t, "revision based on a stale version", err, content.ErrConflict)
	_, err = revise(repo, "missing", 1, v2)
	wantErr(t, "revision of an unknown collection", err, content.ErrNotFound)

	first, err := repo.SchemaRevision(ctx, "articles", 1)
	if err != nil || first.Collection != "articles" || !jsonEqual(first.Schema, emptySchema) {
		t.Fatalf("SchemaRevision(1) = %+v, %v; want the original schema", first, err)
	}
	all, err := repo.SchemaRevisions(ctx, "articles")
	if err != nil || len(all) != 2 || all[1].Version != 2 || !jsonEqual(all[1].Schema, v2) {
		t.Fatalf("SchemaRevisions() = %+v, %v; want versions 1 and 2", all, err)
	}
	if c, _ := repo.Collection(ctx, "articles"); c.SchemaVersion != 2 {
		t.Fatalf("current version = %d, want 2", c.SchemaVersion)
	}

	_, err = repo.SchemaRevision(ctx, "articles", 3)
	wantErr(t, "unknown version", err, content.ErrNotFound)
	// A version beyond the int4 column is not a server error: no such version can exist (API contract gate).
	for _, version := range []int{math.MaxInt32 + 1, math.MinInt32 - 1, math.MaxInt64} {
		_, err = repo.SchemaRevision(ctx, "articles", version)
		wantErr(t, "version out of the column's range", err, content.ErrNotFound)
	}
	_, err = repo.SchemaRevisions(ctx, "missing")
	wantErr(t, "revisions of an unknown collection", err, content.ErrNotFound)
}

func TestEntriesAreStoredAsJSONB(t *testing.T) {
	repo := NewRepository(testDB(t))
	ctx := t.Context()
	newCollection(t, repo, "articles")
	first := newEntry(t, repo, "articles", "first")
	second := newEntry(t, repo, "articles", "second")

	if first.ID == "" || first.Status != "draft" || first.SchemaVersion != 1 {
		t.Fatalf("CreateEntry() = %+v, want an ID, draft status and schema version 1", first)
	}
	got, err := repo.Entry(ctx, first.ID)
	if err != nil || got.Collection != "articles" || !jsonEqual(got.Data, first.Data) {
		t.Fatalf("Entry() = %+v, %v; want the stored entry", got, err)
	}
	var matches int
	err = repo.db.QueryRow(ctx, `SELECT count(*) FROM entries WHERE data @> '{"title": "first"}'`).Scan(&matches)
	if err != nil || matches != 1 {
		t.Fatalf("JSONB containment query = %d, %v; want 1", matches, err)
	}
	all, err := repo.FindEntries(ctx, newestFirst("articles"))
	if err != nil || len(all) != 2 || all[0].ID != second.ID {
		t.Fatalf("Entries() = %+v, %v; want the newest first", all, err)
	}
}

func TestEntryWritesAreChecked(t *testing.T) {
	repo := NewRepository(testDB(t))
	ctx := t.Context()
	newCollection(t, repo, "articles")
	newEntry(t, repo, "articles", "taken")
	data := json.RawMessage(`{}`)

	if _, err := repo.CreateEntry(ctx, content.Entry{Collection: "articles", SchemaVersion: 1, Slug: "taken", Locale: "fr", Data: data}, ev()); err != nil {
		t.Fatalf("same slug in another locale = %v, want nil", err)
	}
	cases := map[string]struct {
		entry content.Entry
		want  error
	}{
		"duplicate slug":     {content.Entry{Collection: "articles", SchemaVersion: 1, Slug: "taken", Locale: "en", Data: data}, content.ErrConflict},
		"stale schema":       {content.Entry{Collection: "articles", SchemaVersion: 7, Slug: "new", Locale: "en", Data: data}, content.ErrConflict},
		"unknown collection": {content.Entry{Collection: "missing", SchemaVersion: 1, Slug: "new", Locale: "en", Data: data}, content.ErrNotFound},
	}
	for name, tc := range cases {
		_, err := repo.CreateEntry(ctx, tc.entry, ev())
		wantErr(t, name, err, tc.want)
	}
}

func TestEntryUpdatesRecordTheCurrentSchemaVersion(t *testing.T) {
	repo := NewRepository(testDB(t))
	ctx := t.Context()
	newCollection(t, repo, "articles")
	e := newEntry(t, repo, "articles", "draft-one")
	if _, err := revise(repo, "articles", 1, emptySchema); err != nil {
		t.Fatal(err)
	}

	e.Slug, e.SchemaVersion, e.Data = "renamed", 2, json.RawMessage(`{"title": "Renamed"}`)
	updated, err := repo.UpdateEntry(ctx, e, content.RevisionUpdate, content.Expect{}, ev())
	if err != nil || updated.Collection != "articles" || !updated.UpdatedAt.After(updated.CreatedAt) {
		t.Fatalf("UpdateEntry() = %+v, %v", updated, err)
	}
	if got, _ := repo.Entry(ctx, e.ID); got.Slug != "renamed" || got.SchemaVersion != 2 {
		t.Fatalf("Entry() after update = %+v, want slug renamed at schema version 2", got)
	}

	e.SchemaVersion = 1
	_, err = repo.UpdateEntry(ctx, e, content.RevisionUpdate, content.Expect{}, ev())
	wantErr(t, "update on a stale schema", err, content.ErrConflict)
	for _, id := range []string{"not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
		_, err = repo.UpdateEntry(ctx, content.Entry{ID: id, SchemaVersion: 2, Slug: "x", Locale: "en", Data: e.Data}, content.RevisionUpdate, content.Expect{}, ev())
		wantErr(t, "update of "+id, err, content.ErrNotFound)
	}
}

func TestDeletedEntriesDisappearFromReads(t *testing.T) {
	repo := NewRepository(testDB(t))
	ctx := t.Context()
	newCollection(t, repo, "articles")
	e := newEntry(t, repo, "articles", "gone")

	if err := repo.DeleteEntry(ctx, e.ID, ev()); err != nil {
		t.Fatalf("DeleteEntry() = %v", err)
	}
	wantErr(t, "second delete", repo.DeleteEntry(ctx, e.ID, ev()), content.ErrNotFound)
	_, err := repo.Entry(ctx, e.ID)
	wantErr(t, "read of a deleted entry", err, content.ErrNotFound)
	if all, err := repo.FindEntries(ctx, newestFirst("articles")); err != nil || len(all) != 0 {
		t.Fatalf("FindEntries() = %+v, %v; want an empty list", all, err)
	}
	newEntry(t, repo, "articles", "gone") // the slug is free again
}

// Every method reports a database failure instead of hiding it.
func TestDatabaseFailuresAreReported(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	db.Close()
	ctx := context.Background()
	e := content.Entry{ID: "00000000-0000-0000-0000-000000000000", Collection: "a", SchemaVersion: 1, Slug: "a", Locale: "en", Data: emptySchema}

	calls := map[string]func() error{
		"CreateCollection": func() error {
			_, err := repo.CreateCollection(ctx, content.Collection{Handle: "a"}, emptySchema, nil, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "test"}, Action: "collection.create"})
			return err
		},
		"Collection":       func() error { _, err := repo.Collection(ctx, "a"); return err },
		"Collections":      func() error { _, err := repo.Collections(ctx); return err },
		"ApplySchema":      func() error { _, err := revise(repo, "a", 1, emptySchema); return err },
		"LockSchemas":      func() error { _, err := repo.LockSchemas(ctx); return err },
		"EntryCollections": func() error { _, err := repo.EntryCollections(ctx, nil); return err },
		"FieldSets":        func() error { _, err := repo.FieldSets(ctx); return err },
		"CreateFieldSet":   func() error { return repo.CreateFieldSet(ctx, content.StoredFieldSet{}, audit.Event{}) },
		"DeleteFieldSet":   func() error { return repo.DeleteFieldSet(ctx, "x", audit.Event{}) },
		"Referrers":        func() error { _, _, err := repo.Referrers(ctx, nil, "", 1); return err },
		"TranslationGroups": func() error {
			_, err := repo.TranslationGroups(ctx, []string{e.ID})
			return err
		},
		"RankByTerms":     func() error { _, err := repo.RankByTerms(ctx, content.RelatedQuery{}); return err },
		"SchemaRevision":  func() error { _, err := repo.SchemaRevision(ctx, "a", 1); return err },
		"SchemaRevisions": func() error { _, err := repo.SchemaRevisions(ctx, "a"); return err },
		"CreateEntry":     func() error { _, err := repo.CreateEntry(ctx, e, ev()); return err },
		"UpdateEntry": func() error {
			_, err := repo.UpdateEntry(ctx, e, content.RevisionUpdate, content.Expect{}, ev())
			return err
		},
		"Entry":       func() error { _, err := repo.Entry(ctx, e.ID); return err },
		"FindEntries": func() error { _, err := repo.FindEntries(ctx, newestFirst("a")); return err },
		"UpdateCollection": func() error {
			_, err := repo.UpdateCollection(ctx, content.Collection{Handle: "a"}, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "test"}, Action: "collection.update"})
			return err
		},
		"DeleteCollection": func() error {
			return repo.DeleteCollection(ctx, "a", audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "test"}, Action: "collection.delete"})
		},
		"DeleteEntry":    func() error { return repo.DeleteEntry(ctx, e.ID, ev()) },
		"PublishedEntry": func() error { _, err := repo.PublishedEntry(ctx, e.ID); return err },
		"ChangeEntry": func() error {
			_, err := repo.ChangeEntry(ctx, e.ID, func(e content.Entry) (content.Entry, audit.Event, error) { return e, ev(), nil })
			return err
		},
		"DueEntries":   func() error { _, err := repo.DueEntries(ctx, time.Now()); return err },
		"SaveAutosave": func() error { _, err := repo.SaveAutosave(ctx, e.ID, content.Revision{}, ev()); return err },
		"Revisions":    func() error { _, err := repo.Revisions(ctx, e.ID, 0, 1); return err },
		"Revision":     func() error { _, err := repo.Revision(ctx, e.ID, 1); return err },
	}
	for name, call := range calls {
		if err := call(); err == nil || errors.Is(err, content.ErrNotFound) || errors.Is(err, content.ErrConflict) {
			t.Errorf("%s on a closed pool = %v, want the database error", name, err)
		}
	}
}

func newestFirst(collection string) content.EntryQuery {
	return content.EntryQuery{Collection: collection, Sort: []content.SortKey{{Field: "created_at", Descending: true}}, Limit: 100}
}

func jsonEqual(a, b json.RawMessage) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	ja, _ := json.Marshal(x)
	jb, _ := json.Marshal(y)
	return string(ja) == string(jb)
}

// revise publishes the next schema of a collection, keeping its entries as they are.
func revise(repo *Repository, collection string, basedOn int, schema json.RawMessage) (content.SchemaRevision, error) {
	all, err := repo.ApplySchema(context.Background(), []content.SchemaChange{{
		Kind: content.CollectionDefinition, Handle: collection, BasedOn: basedOn, Schema: schema,
		Event: audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "test"}, Action: "schema.update", Target: collection},
	}}, func() error { return nil })
	if err != nil {
		return content.SchemaRevision{}, err
	}
	return all[0], nil
}

// F-USR-01, F-USR-03: a change of the collections that cannot give its grants or cannot be audited
// does not happen.
func TestCollectionChangesAreAllOrNothing(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	ctx := t.Context()
	newCollection(t, repo, "kept")
	grant := []content.RoleGrant{{Role: "editor", Scope: permission.All,
		Permission: capability.Permission{Resource: "entries", Qualifier: "new", Action: capability.Read}}}
	line := audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "test"}, Action: "collection.change"}
	create := func(grants []content.RoleGrant) error {
		_, err := repo.CreateCollection(ctx, content.Collection{Handle: "new", Name: "New"}, emptySchema, grants, line)
		return err
	}
	drop := func(table string) {
		if _, err := db.Exec(ctx, "ALTER TABLE "+table+" RENAME TO "+table+"_away"); err != nil {
			t.Fatal(err)
		}
	}
	drop("audit_log")
	if create(grant) == nil {
		t.Error("created without its audit line")
	}
	if _, err := repo.UpdateCollection(ctx, content.Collection{Handle: "kept", Name: "Renamed"}, line); err == nil {
		t.Error("updated without its audit line")
	}
	if repo.DeleteCollection(ctx, "kept", line) == nil {
		t.Error("deleted without its audit line")
	}
	drop("permissions")
	if create(grant) == nil {
		t.Error("created without its grants")
	}
	if repo.DeleteCollection(ctx, "kept", line) == nil {
		t.Error("deleted and left its grants")
	}
	all, err := repo.Collections(ctx)
	if err != nil || len(all) != 1 || all[0].Name != "Name of kept" {
		t.Fatalf("Collections() = %+v, %v; want the one, unchanged", all, err)
	}
}

// F-CONT-01: a schema PostgreSQL cannot hold (a NUL character) is the caller's mistake, not a server error.
func TestAnUnstorableSchemaIsRefusedAsInvalid(t *testing.T) {
	repo := NewRepository(testDB(t))
	_, err := repo.CreateCollection(t.Context(), content.Collection{Handle: "nul", Name: "Nul"}, []byte(`{"title": "a\u0000"}`), nil, audit.Event{})
	if !errors.Is(err, content.ErrInvalid) {
		t.Errorf("CreateCollection() = %v, want ErrInvalid", err)
	}
}

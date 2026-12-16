package postgres

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/content"
)

// Spec: F-CONT-09, ADR-0050: ApplySchema reviews every stored copy, then stores all or nothing.

func change(basedOn int, review func(content.StoredCopy) json.RawMessage) []content.SchemaChange {
	return []content.SchemaChange{{
		Kind: content.CollectionDefinition, Handle: "articles", Name: "Posts", BasedOn: basedOn, Schema: emptySchema, Event: ev(),
		Renames: []content.Rename{{From: "title", To: "name"}}, Review: review,
	}}
}

func TestApplySchemaRewritesWhatTheReviewReturns(t *testing.T) {
	repo := NewRepository(testDB(t))
	ctx := t.Context()
	newCollection(t, repo, "articles")
	e := newEntry(t, repo, "articles", "one")
	gone := newEntry(t, repo, "articles", "two")
	if err := repo.DeleteEntry(ctx, gone.ID, ev()); err != nil {
		t.Fatal(err)
	}
	// Publish the first revision and schedule it again behind a newer working copy.
	if _, err := repo.db.Exec(ctx, `UPDATE entries SET published_revision = 1, published_schema_version = 1,
		published_slug = slug, published_locale = locale, published_data = data, published_at = now(),
		status = 'scheduled', scheduled_revision = 1, publish_at = now() WHERE id = $1`, e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpdateEntry(ctx, content.Entry{ID: e.ID, SchemaVersion: 1, Slug: "one", Locale: "en", Data: json.RawMessage(`{"title": "new"}`)},
		content.RevisionUpdate, content.Expect{}, ev()); err != nil {
		t.Fatal(err)
	}
	unlock, err := repo.LockSchemas(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()

	var seen []string
	review := func(c content.StoredCopy) json.RawMessage {
		seen = append(seen, c.Slug+" "+c.Copy)
		if c.Trashed || c.Copy == content.ScheduledCopy {
			return nil
		}
		return json.RawMessage(`{"name": "` + c.Copy + `"}`)
	}
	refusal := errors.New("no")
	if _, err := repo.ApplySchema(ctx, change(1, review), func() error { return refusal }); !errors.Is(err, refusal) {
		t.Fatalf("ApplySchema() = %v, want the refusal", err)
	}
	if got, _ := repo.Entry(ctx, e.ID); string(got.Data) != `{"title": "new"}` {
		t.Fatalf("a refused change rewrote %s", got.Data)
	}
	seen = nil
	revisions, err := repo.ApplySchema(ctx, change(1, review), func() error { return nil })
	if err != nil || len(revisions) != 1 || revisions[0].Version != 2 || revisions[0].AuthorID != "test" || len(seen) != 4 {
		t.Fatalf("ApplySchema() = %+v, %v, reviewed %v", revisions, err, seen)
	}
	checkRewritten(t, repo, e.ID)
	_, err = repo.ApplySchema(ctx, change(1, nil), func() error { return nil })
	wantErr(t, "a stale version", err, content.ErrConflict)
}

func checkRewritten(t *testing.T, repo *Repository, id string) {
	t.Helper()
	ctx := t.Context()
	got, err := repo.Entry(ctx, id)
	if err != nil || string(got.Data) != `{"name": "working"}` || got.Revision != 3 || got.SchemaVersion != 2 {
		t.Fatalf("working copy = %+v, %v", got, err)
	}
	published, err := repo.PublishedEntry(ctx, id)
	if err != nil || string(published.Data) != `{"name": "published"}` || published.SchemaVersion != 2 {
		t.Fatalf("published copy = %+v, %v", published, err)
	}
	if c, _ := repo.Collection(ctx, "articles"); c.Name != "Posts" {
		t.Errorf("name = %q", c.Name)
	}
}

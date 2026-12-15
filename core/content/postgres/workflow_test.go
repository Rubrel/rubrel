package postgres

import (
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
)

// F-EDIT-03 and F-EDIT-04 at the repository: the published copy, the revisions and the audit lines
// are written with the change they describe (ADR 0044). The rules are tested in core/content.
func TestRepositoryStoresRevisionsAndPublishedCopies(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	ctx := t.Context()
	if _, err := repo.CreateCollection(ctx, content.Collection{Handle: "a", Name: "A"}, emptySchema, nil, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "test"}, Action: "collection.create"}); err != nil {
		t.Fatal(err)
	}
	e := newEntry(t, repo, "a", "one")
	now := time.Now().UTC().Truncate(time.Second)
	online := func(revision int, at *time.Time) (content.Entry, error) {
		return repo.ChangeEntry(ctx, e.ID, func(e content.Entry) (content.Entry, audit.Event, error) {
			e.Status, e.Publication.PublishedRevision, e.Publication.PublishedAt = content.Published, revision, at
			return e, ev(), nil
		})
	}
	_, err := repo.PublishedEntry(ctx, e.ID)
	wantErr(t, "published entry of a draft", err, content.ErrNotFound)
	got, err := online(1, &now)
	if err != nil || got.Publication.PublishedRevision != 1 || !got.Publication.PublishedAt.Equal(now) {
		t.Fatalf("ChangeEntry() = %+v, %v", got.Publication, err)
	}
	e.Data = json.RawMessage(`{"title": "two"}`)
	if e, err = repo.UpdateEntry(ctx, e, content.RevisionUpdate, content.Expect{}, ev()); err != nil || e.Revision != 2 {
		t.Fatalf("UpdateEntry() = %+v, %v", e, err)
	}
	published, err := repo.PublishedEntry(ctx, e.ID)
	if err != nil || !jsonEqual(published.Data, json.RawMessage(`{"title": "one"}`)) || published.Revision != 1 {
		t.Fatalf("PublishedEntry() = %s, %v; want the first copy", published.Data, err)
	}

	storeAutosaveAndDue(t, repo, e.ID, now, online)
	var lines int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action NOT LIKE 'collection.%'`).Scan(&lines); err != nil || lines != 6 {
		t.Fatalf("%d audit lines, %v; want one per write and one for the autosave", lines, err)
	}
}

func storeAutosaveAndDue(t *testing.T, repo *Repository, id string, now time.Time, online func(int, *time.Time) (content.Entry, error)) {
	t.Helper()
	ctx := t.Context()
	autosave := content.Revision{SchemaVersion: 1, Slug: "one", Locale: "en", Data: emptySchema, BasedOn: 2, Author: ev().Actor}
	for range 2 {
		saved, err := repo.SaveAutosave(ctx, id, autosave, ev())
		if err != nil || saved.Number != 3 || saved.Reason != content.RevisionAutosave {
			t.Fatalf("SaveAutosave() = %+v, %v", saved, err)
		}
	}
	all, err := repo.Revisions(ctx, id, 3, 10)
	if err != nil || len(all) != 2 || all[0].Number != 2 {
		t.Fatalf("Revisions() = %+v, %v", all, err)
	}
	_, err = repo.Revision(ctx, id, 9)
	wantErr(t, "unknown revision", err, content.ErrNotFound)
	_, err = repo.SaveAutosave(ctx, "00000000-0000-0000-0000-000000000000", autosave, ev())
	wantErr(t, "autosave of an unknown entry", err, content.ErrNotFound)

	refused := errors.New("refused")
	_, err = repo.ChangeEntry(ctx, id, func(e content.Entry) (content.Entry, audit.Event, error) { return e, ev(), refused })
	wantErr(t, "refused change", err, refused)

	past := now.Add(-time.Hour)
	if _, err := repo.ChangeEntry(ctx, id, func(e content.Entry) (content.Entry, audit.Event, error) {
		e.Publication.UnpublishAt, e.Publication.ScheduledBy = &past, ev().Actor
		return e, ev(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if ids, err := repo.DueEntries(ctx, now); err != nil || len(ids) != 1 || ids[0] != id {
		t.Fatalf("DueEntries() = %v, %v", ids, err)
	}
	if got, err := online(0, nil); err != nil || got.Live() {
		t.Fatalf("taken offline = %+v, %v", got.Publication, err)
	}
}

// A revision or version number beyond the int4 columns is a stale write or a missing revision, never a
// driver error that surfaces as a 500 (API contract gate, harness/contract).
func TestRevisionNumbersBeyondTheColumnsAreNeitherFoundNorServerErrors(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	ctx := t.Context()
	if _, err := repo.CreateCollection(ctx, content.Collection{Handle: "a", Name: "A"}, emptySchema, nil, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "test"}, Action: "collection.create"}); err != nil {
		t.Fatal(err)
	}
	e := newEntry(t, repo, "a", "one")
	for _, n := range []int{math.MaxInt64, math.MaxInt32 + 1, math.MinInt64} {
		_, err := repo.Revision(ctx, e.ID, n)
		wantErr(t, "revision out of range", err, content.ErrNotFound)
		_, err = repo.UpdateEntry(ctx, e, content.RevisionUpdate, content.Expect{Revision: n}, ev())
		wantErr(t, "update expecting a revision out of range", err, content.ErrConflict)
		_, err = repo.SaveAutosave(ctx, e.ID, content.Revision{SchemaVersion: 1, Slug: "one", Locale: "en", Data: emptySchema, BasedOn: n, Author: ev().Actor}, ev())
		wantErr(t, "autosave based on a revision out of range", err, content.ErrInvalid)
		if page, err := repo.Revisions(ctx, e.ID, n, 10); err != nil || (n > 0 && len(page) != 1) || (n < 0 && len(page) != 0) {
			t.Fatalf("Revisions(before %d) = %d revisions, %v; want all of them before a huge number and none before a negative one", n, len(page), err)
		}
	}
}

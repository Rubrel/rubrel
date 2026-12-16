package content

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/rubrel/rubrel/core/audit"

	"github.com/rubrel/rubrel/core/validation"
)

// Unit tests of the content service (F-CONT-01, F-CONT-09) on an in-memory repository. The same
// behavior is checked against PostgreSQL in core/content/postgres.

const articleSchema = `{"type": "object", "required": ["title"], "properties": {"title": {"type": "string"}}}`

func newService(t *testing.T) (*Service, *memoryRepo) {
	t.Helper()
	repo := &memoryRepo{collections: map[string]Collection{}, revisions: map[string][]SchemaRevision{}, entries: map[string]Entry{}}
	s := NewService(repo)
	if _, err := s.CreateCollection(t.Context(), Collection{Handle: "articles", Name: "Articles"}, json.RawMessage(articleSchema)); err != nil {
		t.Fatalf("CreateCollection() = %v", err)
	}
	return s, repo
}

func TestCreateCollectionDefaultsToDateSorting(t *testing.T) {
	s, _ := newService(t)
	c, err := s.Collection(t.Context(), "articles")
	if err != nil || c.Sort != SortByDate || c.SchemaVersion != 1 {
		t.Fatalf("Collection() = %+v, %v; want date sorting at schema version 1", c, err)
	}
	if all, err := s.Collections(t.Context()); err != nil || len(all) != 1 {
		t.Fatalf("Collections() = %+v, %v", all, err)
	}
}

func TestCreateCollectionRejectsInvalidInput(t *testing.T) {
	s, _ := newService(t)
	cases := map[string]struct {
		collection Collection
		schema     string
	}{
		"handle with capitals": {Collection{Handle: "Articles", Name: "A"}, articleSchema},
		"empty handle":         {Collection{Handle: "", Name: "A"}, articleSchema},
		"missing name":         {Collection{Handle: "news"}, articleSchema},
		"unknown sort mode":    {Collection{Handle: "news", Name: "News", Sort: "random"}, articleSchema},
		"invalid schema":       {Collection{Handle: "news", Name: "News"}, `{"type": "nope"}`},
	}
	for name, tc := range cases {
		_, err := s.CreateCollection(t.Context(), tc.collection, json.RawMessage(tc.schema))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
}

func TestEntriesAreValidatedAgainstTheCurrentSchema(t *testing.T) {
	s, _ := newService(t)
	ctx := t.Context()
	e, err := s.CreateEntry(ctx, Entry{Collection: "articles", Slug: "hello", Data: json.RawMessage(`{"title": "Hello"}`)})
	if err != nil || e.SchemaVersion != 1 || e.Locale != DefaultLocale || e.Status != "draft" {
		t.Fatalf("CreateEntry() = %+v, %v; want a draft in the default locale at schema version 1", e, err)
	}

	_, err = s.CreateEntry(ctx, Entry{Collection: "articles", Slug: "untitled", Data: json.RawMessage(`{}`)})
	var invalid *validation.Error
	if !errors.Is(err, ErrInvalid) || !errors.As(err, &invalid) {
		t.Fatalf("CreateEntry() without title = %v, want ErrInvalid with field details", err)
	}
	cases := map[string]Entry{
		"bad slug":           {Collection: "articles", Slug: "Hello World", Data: json.RawMessage(`{"title": "x"}`)},
		"bad locale":         {Collection: "articles", Slug: "x", Locale: "French!", Data: json.RawMessage(`{"title": "x"}`)},
		"unknown collection": {Collection: "missing", Slug: "x", Data: json.RawMessage(`{"title": "x"}`)},
	}
	for name, entry := range cases {
		if _, err := s.CreateEntry(ctx, entry); err == nil {
			t.Errorf("%s: CreateEntry() = nil, want an error", name)
		}
	}
}

// F-CONT-09: a schema change is a new version; entries keep the version they were written with,
// and undoing the change republishes the old schema as a new version.
func TestSchemaChangesAreVersionedAndCanBeUndone(t *testing.T) {
	s, _ := newService(t)
	ctx := t.Context()
	old, _ := s.CreateEntry(ctx, Entry{Collection: "articles", Slug: "old", Data: json.RawMessage(`{"title": "Old"}`)})
	v2 := `{"type": "object", "required": ["title", "summary"], "properties": {"title": {"type": "string"}}}`

	if rev, err := s.ReviseSchema(ctx, "articles", 1, json.RawMessage(v2)); err != nil || rev.Version != 2 {
		t.Fatalf("ReviseSchema() = %+v, %v; want version 2", rev, err)
	}
	if _, err := s.ReviseSchema(ctx, "articles", 1, json.RawMessage(v2)); !errors.Is(err, ErrConflict) {
		t.Fatalf("ReviseSchema() on a stale version = %v, want ErrConflict", err)
	}
	if _, err := s.ReviseSchema(ctx, "articles", 2, json.RawMessage(`{"type": 1}`)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ReviseSchema() with an invalid schema = %v, want ErrInvalid", err)
	}
	if got, _ := s.Entry(ctx, "articles", old.ID); got.SchemaVersion != 1 {
		t.Fatalf("existing entry moved to schema version %d, want 1", got.SchemaVersion)
	}
	if _, err := s.UpdateEntry(ctx, Entry{Collection: "articles", ID: old.ID, Slug: "old", Data: old.Data}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("UpdateEntry() missing the new required field = %v, want ErrInvalid", err)
	}
	updated, err := s.UpdateEntry(ctx, Entry{Collection: "articles", ID: old.ID, Slug: "old", Data: json.RawMessage(`{"title": "Old", "summary": "S"}`)})
	if err != nil || updated.SchemaVersion != 2 || updated.Collection != "articles" {
		t.Fatalf("UpdateEntry() = %+v, %v; want the entry at schema version 2", updated, err)
	}

	reverted, err := s.RevertSchema(ctx, "articles", 2, 1)
	if err != nil || reverted.Version != 3 || string(reverted.Schema) != articleSchema {
		t.Fatalf("RevertSchema() = %+v, %v; want version 3 holding version 1's schema", reverted, err)
	}
	if _, err := s.RevertSchema(ctx, "articles", 3, 9); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RevertSchema() to an unknown version = %v, want ErrNotFound", err)
	}
	if all, _ := s.SchemaRevisions(ctx, "articles"); len(all) != 3 {
		t.Fatalf("SchemaRevisions() = %d versions, want 3", len(all))
	}
}

func TestUpdateAndDeleteUnknownEntries(t *testing.T) {
	s, _ := newService(t)
	ctx := t.Context()
	if _, err := s.UpdateEntry(ctx, Entry{Collection: "articles", ID: "missing", Slug: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateEntry() = %v, want ErrNotFound", err)
	}
	if err := s.DeleteEntry(ctx, "articles", "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("DeleteEntry() = %v, want ErrNotFound", err)
	}
	e, _ := s.CreateEntry(ctx, Entry{Collection: "articles", Slug: "x", Data: json.RawMessage(`{"title": "X"}`)})
	if _, err := s.UpdateEntry(ctx, Entry{Collection: "articles", ID: e.ID, Slug: "Not A Slug"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("UpdateEntry() with a bad slug = %v, want ErrInvalid", err)
	}
	if err := s.DeleteEntry(ctx, "articles", e.ID); err != nil {
		t.Fatalf("DeleteEntry() = %v", err)
	}
	if page, err := s.Entries(ctx, "articles", QueryParams{}); err != nil || len(page.Entries) != 0 {
		t.Fatalf("Entries() = %+v, %v; want none", page, err)
	}
}

// A stored revision that no longer compiles, or that has vanished, blocks writes instead of letting
// unvalidated data in.
func TestBrokenStoredSchemaBlocksWrites(t *testing.T) {
	for name, revisions := range map[string][]SchemaRevision{
		"corrupt revision": {{Collection: "articles", Version: 1, Schema: json.RawMessage(`{"type": "nope"}`)}},
		"missing revision": nil,
	} {
		s, repo := newService(t)
		repo.revisions["articles"] = revisions
		if _, err := s.CreateEntry(t.Context(), Entry{Collection: "articles", Slug: "x", Data: json.RawMessage(`{"title": "x"}`)}); err == nil {
			t.Errorf("%s: CreateEntry() = nil, want an error", name)
		}
	}
}

// memoryRepo is a minimal in-memory Repository with the same conflict rules as PostgreSQL.
type memoryRepo struct {
	Repository  // the publication workflow is tested on PostgreSQL (workflow_test.go)
	collections map[string]Collection
	revisions   map[string][]SchemaRevision
	entries     map[string]Entry
	nextID      int
	lastQuery   EntryQuery
}

func (m *memoryRepo) CreateCollection(_ context.Context, c Collection, schema json.RawMessage, _ []RoleGrant, _ audit.Event) (Collection, error) {
	c.SchemaVersion = 1
	m.collections[c.Handle] = c
	m.revisions[c.Handle] = []SchemaRevision{{Collection: c.Handle, Version: 1, Schema: schema}}
	return c, nil
}

func (m *memoryRepo) Collection(_ context.Context, handle string) (Collection, error) {
	c, ok := m.collections[handle]
	if !ok {
		return c, ErrNotFound
	}
	return c, nil
}

func (m *memoryRepo) Collections(context.Context) ([]Collection, error) {
	all := make([]Collection, 0, len(m.collections))
	for _, c := range m.collections {
		all = append(all, c)
	}
	return all, nil
}

// review hands the entries of a changed collection to its review and keeps what it rewrites.
func (m *memoryRepo) review(change SchemaChange) map[string]json.RawMessage {
	rewritten := map[string]json.RawMessage{}
	for id, e := range m.entries {
		if e.Collection != change.Handle || change.Review == nil {
			continue
		}
		if data := change.Review(StoredCopy{EntryID: id, Slug: e.Slug, Copy: WorkingCopy, Data: e.Data}); data != nil {
			rewritten[id] = data
		}
	}
	return rewritten
}

func (m *memoryRepo) FieldSets(context.Context) ([]StoredFieldSet, error) { return nil, nil }

func (m *memoryRepo) CreateFieldSet(context.Context, StoredFieldSet, audit.Event) error { return nil }

func (m *memoryRepo) DeleteFieldSet(context.Context, string, audit.Event) error { return nil }

func (m *memoryRepo) EntryCollections(context.Context, []string) (map[string]Referrer, error) {
	return nil, nil
}

func (m *memoryRepo) Referrers(context.Context, []Containment, string, int) ([]Referrer, int, error) {
	return nil, 0, nil
}

func (m *memoryRepo) LockSchemas(context.Context) (func(), error) { return func() {}, nil }

func (m *memoryRepo) ApplySchema(ctx context.Context, changes []SchemaChange, decide func() error) ([]SchemaRevision, error) {
	var out []SchemaRevision
	for _, change := range changes {
		c, err := m.Collection(ctx, change.Handle)
		if err != nil || c.SchemaVersion != change.BasedOn {
			return nil, errors.Join(err, ErrConflict)
		}
		rewritten := m.review(change)
		if err := decide(); err != nil {
			return nil, err
		}
		for id, data := range rewritten {
			e := m.entries[id]
			e.Data = data
			m.entries[id] = e
		}
		c.SchemaVersion++
		m.collections[c.Handle] = c
		rev := SchemaRevision{Collection: c.Handle, Version: c.SchemaVersion, Schema: change.Schema}
		m.revisions[c.Handle] = append(m.revisions[c.Handle], rev)
		out = append(out, rev)
	}
	return out, nil
}

func (m *memoryRepo) SchemaRevision(_ context.Context, collection string, version int) (SchemaRevision, error) {
	i := slices.IndexFunc(m.revisions[collection], func(r SchemaRevision) bool { return r.Version == version })
	if i < 0 {
		return SchemaRevision{}, ErrNotFound
	}
	return m.revisions[collection][i], nil
}

func (m *memoryRepo) SchemaRevisions(_ context.Context, collection string) ([]SchemaRevision, error) {
	return m.revisions[collection], nil
}

func (m *memoryRepo) CreateEntry(_ context.Context, e Entry, _ audit.Event) (Entry, error) {
	m.nextID++
	e.ID = fmt.Sprintf("%03d", m.nextID)
	m.entries[e.ID] = e
	return e, nil
}

func (m *memoryRepo) UpdateEntry(_ context.Context, e Entry, _ string, _ Expect, _ audit.Event, _ ...Rewrite) (Entry, error) {
	stored := m.entries[e.ID]
	stored.Slug, stored.Locale, stored.Data, stored.SchemaVersion = e.Slug, e.Locale, e.Data, e.SchemaVersion
	m.entries[e.ID] = stored
	return stored, nil
}

func (m *memoryRepo) Locales(context.Context) (Locales, error) { return Locales{}, nil }

func (m *memoryRepo) Entry(_ context.Context, id string) (Entry, error) {
	e, ok := m.entries[id]
	if !ok {
		return e, ErrNotFound
	}
	return e, nil
}

// FindEntries records the query and returns the entries of the collection in ID order, after q.After:
// filters are compiled to SQL, so their semantics are tested on PostgreSQL.
func (m *memoryRepo) FindEntries(_ context.Context, q EntryQuery) ([]Entry, error) {
	m.lastQuery = q
	var all []Entry
	for _, e := range m.entries {
		if e.Collection == q.Collection && (q.After == nil || e.ID > q.After.ID) {
			all = append(all, e)
		}
	}
	slices.SortFunc(all, func(a, b Entry) int { return cmp.Compare(a.ID, b.ID) })
	return all[:min(len(all), q.Limit)], nil
}

func (m *memoryRepo) UpdateCollection(_ context.Context, c Collection, _ audit.Event) (Collection, error) {
	c.SchemaVersion = m.collections[c.Handle].SchemaVersion // the schema changes through revisions only
	m.collections[c.Handle] = c
	return c, nil
}

func (m *memoryRepo) DeleteCollection(_ context.Context, handle string, _ audit.Event) error {
	if _, ok := m.collections[handle]; !ok {
		return ErrNotFound
	}
	for _, e := range m.entries {
		if e.Collection == handle {
			return ErrConflict
		}
	}
	delete(m.collections, handle)
	return nil
}

func (m *memoryRepo) DeleteEntry(_ context.Context, id string, _ audit.Event) error {
	if _, ok := m.entries[id]; !ok {
		return ErrNotFound
	}
	delete(m.entries, id)
	return nil
}

// ADR 0088: what has committed is told even when the writer has gone away.
func TestTheListenersAreNotCancelledWithTheWriter(t *testing.T) {
	repo := &memoryRepo{collections: map[string]Collection{}, revisions: map[string][]SchemaRevision{}, entries: map[string]Entry{}}
	var told []error
	s := NewService(repo, WithOnChange(func(ctx context.Context, _ Change) { told = append(told, ctx.Err()) }))
	ctx, gone := context.WithCancel(t.Context())
	gone()
	if _, err := s.CreateCollection(ctx, Collection{Handle: "articles", Name: "Articles"}, json.RawMessage(articleSchema)); err != nil {
		t.Fatal(err)
	}
	if len(told) != 1 || told[0] != nil {
		t.Errorf("told with %v, want one context that is not cancelled", told)
	}
}

// ADR 0012: caches forget what a write changed, after it committed and only if it succeeded.
func TestWritesReportWhatChanged(t *testing.T) {
	repo := &memoryRepo{collections: map[string]Collection{}, revisions: map[string][]SchemaRevision{}, entries: map[string]Entry{}}
	var changes []Change
	s := NewService(repo, WithOnChange(func(_ context.Context, c Change) { changes = append(changes, c) }))
	ctx := t.Context()
	if _, err := s.CreateCollection(ctx, Collection{Handle: "articles", Name: "Articles"}, json.RawMessage(articleSchema)); err != nil {
		t.Fatal(err)
	}
	e, err := s.CreateEntry(ctx, Entry{Collection: "articles", Slug: "a", Data: json.RawMessage(`{"title": "A"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateEntry(ctx, Entry{Collection: "articles", ID: e.ID, Data: json.RawMessage(`{"title": "B"}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateCollection(ctx, Collection{Handle: "articles", Name: "Posts"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReviseSchema(ctx, "articles", 1, json.RawMessage(`{"type": "object"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RevertSchema(ctx, "articles", 2, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteEntry(ctx, "articles", e.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCollection(ctx, "articles"); err != nil {
		t.Fatal(err)
	}
	created := Change{Collection: "articles", EntryID: e.ID, Slug: "a", Locale: e.Locale, Action: "entries.create"}
	updated := created
	updated.Action = "entries.update"
	collection := Change{Collection: "articles"}
	want := []Change{collection, created, updated, collection, collection, collection,
		{Collection: "articles", EntryID: e.ID, Listing: true, Action: "entries.delete"}, collection}
	if !slices.Equal(changes, want) {
		t.Errorf("changes %v, want %v", changes, want)
	}
	before := len(changes)
	if _, err := s.UpdateEntry(ctx, Entry{Collection: "articles", ID: "nope", Slug: "x"}); err == nil || len(changes) != before {
		t.Errorf("a failed write reports nothing: %v, %d changes", err, len(changes)-before)
	}
}

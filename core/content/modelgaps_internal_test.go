package content

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/permission"
)

// Unit tests of the content model gaps (ADR 0078) on the in-memory repository: validation, cursors
// and what is sent to the repository. The SQL is tested on PostgreSQL in core/content/postgres.

type orderingRepo struct {
	*memoryRepo
	placed  []string
	wanted  []IndexedField
	syncs   int
	syncErr error
	byID    func(ids []string) ([]Entry, error)
}

func (r *orderingRepo) PlaceEntries(_ context.Context, _ string, ids []string, _ audit.Event) error {
	r.placed = ids
	return nil
}

func (r *orderingRepo) SyncIndexes(_ context.Context, wanted []IndexedField) error {
	r.syncs++
	r.wanted = wanted
	return r.syncErr
}

func (r *orderingRepo) EntriesByID(_ context.Context, ids []string, _ bool) ([]Entry, error) {
	return r.byID(ids)
}

func newOrdering(t *testing.T, options ...Option) (*Service, *orderingRepo) {
	t.Helper()
	repo := &orderingRepo{memoryRepo: &memoryRepo{collections: map[string]Collection{}, revisions: map[string][]SchemaRevision{}, entries: map[string]Entry{}}}
	return NewService(repo, options...), repo
}

func TestReorderValidatesAndPlaces(t *testing.T) {
	s, repo := newOrdering(t)
	ctx := t.Context()
	const idA, idB = "00000000-0000-4000-8000-00000000000a", "00000000-0000-4000-8000-00000000000b"
	for _, c := range []Collection{{Handle: "pages", Name: "P", Sort: SortManual}, {Handle: "news", Name: "N"}, {Handle: "site", Name: "S", Kind: KindGlobal}} {
		if _, err := s.CreateCollection(ctx, c, json.RawMessage(`{"type": "object"}`)); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		collection string
		ids        []string
	}{
		"sorted by date": {"news", []string{idA}},
		"global":         {"site", []string{idA}},
		"no entry":       {"pages", nil},
		"too many":       {"pages", make([]string, MaxPlaced+1)},
		"twice":          {"pages", []string{idA, idB, idA}},
	} {
		if err := s.Reorder(ctx, tc.collection, tc.ids); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: Reorder() = %v, want ErrInvalid", name, err)
		}
	}
	if err := s.Reorder(ctx, "missing", []string{idA}); !errors.Is(err, ErrNotFound) {
		t.Errorf("Reorder(missing) = %v, want ErrNotFound", err)
	}
	if err := s.Reorder(ctx, "pages", []string{idB, idA}); err != nil || !slices.Equal(repo.placed, []string{idB, idA}) {
		t.Fatalf("Reorder() = %v, placed %v", err, repo.placed)
	}
	// Placing entries is updating all of them: a role limited to its own entries cannot.
	own := auth.WithPrincipal(ctx, auth.UserPrincipal("u", permission.Compile(permission.Role{Handle: "r", Name: "R", Grants: []permission.Grant{
		{Permission: capability.Permission{Resource: "entries", Qualifier: "pages", Action: capability.Update}, Scope: permission.Own}}})))
	if err := s.Reorder(own, "pages", []string{idA}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("Reorder() with the own scope = %v, want ErrForbidden", err)
	}
	// The admin offers the controls to those who can use them.
	for name, tc := range map[string]struct {
		ctx  context.Context
		c    Collection
		want bool
	}{
		"manual":             {ctx, Collection{Handle: "pages", Sort: SortManual}, true},
		"tree":               {ctx, Collection{Handle: "pages", Sort: SortAsTree}, true},
		"sorted by date":     {ctx, Collection{Handle: "news"}, false},
		"global content":     {ctx, Collection{Handle: "site", Sort: SortManual, Kind: KindGlobal}, false},
		"limited to its own": {own, Collection{Handle: "pages", Sort: SortManual}, false},
		"another collection": {own, Collection{Handle: "other", Sort: SortManual}, false},
	} {
		if got := s.CanReorder(tc.ctx, tc.c); got != tc.want {
			t.Errorf("CanReorder(%s) = %v, want %v", name, got, tc.want)
		}
	}
}

func TestSortKeysOfManualAndTreeOrder(t *testing.T) {
	fields := newSchemaFields(json.RawMessage(`{"properties": {"title": {"type": "string"}}}`))
	cases := map[string]struct {
		mode SortMode
		sort string
		want []SortKey
		code string
	}{
		"date default":    {SortByDate, "", []SortKey{{Field: "created_at", Descending: true}}, ""},
		"manual default":  {SortManual, "", []SortKey{{Field: "_position"}, {Field: "created_at"}}, ""},
		"tree default":    {SortAsTree, "", []SortKey{{Field: "_tree"}}, ""},
		"unknown mode":    {"odd", "", []SortKey{{Field: "created_at", Descending: true}}, ""},
		"position asked":  {SortByDate, "-_position,slug", []SortKey{{Field: "_position", Descending: true}, {Field: "slug"}}, ""},
		"tree alone":      {SortByDate, "_tree", []SortKey{{Field: "_tree"}}, ""},
		"tree with other": {SortByDate, "_tree,slug", nil, CodeMalformed},
		"too many keys":   {SortManual, "slug,created_at,updated_at,_position", []SortKey{{Field: "_position"}, {Field: "created_at"}}, CodeTooManySortKeys},
	}
	for name, tc := range cases {
		problems := &QueryError{}
		got := parseSort(tc.sort, tc.mode, fields, problems)
		if tc.code == "" && (len(problems.Issues) != 0 || !slices.Equal(got, tc.want)) {
			t.Errorf("%s: parseSort() = %v, %v; want %v", name, got, problems.Issues, tc.want)
		}
		if tc.code != "" && (len(problems.Issues) == 0 || problems.Issues[0].Code != tc.code) {
			t.Errorf("%s: issues %v, want code %s", name, problems.Issues, tc.code)
		}
	}
}

func TestSortValuesOfEveryKey(t *testing.T) {
	e := Entry{Slug: "s", Position: 3, Data: json.RawMessage(`{"title": "T", "n": 1.5, "off": null}`)}
	for field, want := range map[string]string{"slug": "s", "_position": "3", "_tree": "", "title": `"T"`, "n": "1.5", "off": "null", "absent": "null"} {
		if got := sortValue(field, e); got != want {
			t.Errorf("sortValue(%s) = %q, want %q", field, got, want)
		}
	}
	if got := sortValue("title", Entry{Data: json.RawMessage(`[`)}); got != "null" {
		t.Errorf("sortValue() of unreadable data = %q, want null", got)
	}
}

func TestIndexedFieldsComeFromTheModel(t *testing.T) {
	s, repo := newOrdering(t)
	ctx := t.Context()
	schema, err := s.CompileModel(ctx, model.Model{Blueprints: []model.Blueprint{{Key: "k", Fields: []model.Field{
		{Key: "title", Type: model.Text, Indexed: true}, {Key: "zeta", Type: model.Number, Indexed: true}, {Key: "free", Type: model.Text},
		{Key: "many", Type: model.Select, Multiple: true, Indexed: true, Options: []model.Option{{Value: "a"}}},
		{Key: "g", Type: model.Group, Indexed: true, Fields: []model.Field{{Key: "x", Type: model.Text, Indexed: true}}},
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, handle := range []string{"b", "a"} {
		if _, err := s.CreateCollection(ctx, Collection{Handle: handle, Name: handle}, schema); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.IndexedFields(ctx)
	want := []IndexedField{{"a", "title"}, {"a", "zeta"}, {"b", "title"}, {"b", "zeta"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("IndexedFields() = %v, %v; want %v", got, err, want)
	}
	if err := s.SyncIndexes(ctx); err != nil || repo.syncs != 1 || !slices.Equal(repo.wanted, want) {
		t.Fatalf("SyncIndexes() = %v, %d syncs, %v", err, repo.syncs, repo.wanted)
	}
	repo.syncErr = errors.New("down")
	if err := s.SyncIndexes(ctx); !errors.Is(err, repo.syncErr) {
		t.Fatalf("SyncIndexes() = %v, want the repository's error", err)
	}
	if got := compareStrings("a", "a"); got != 0 {
		t.Fatalf("compareStrings(a, a) = %d", got)
	}
}

func TestSchemaChangesSyncIndexesOnlyWhenAsked(t *testing.T) {
	plain, plainRepo := newOrdering(t)
	if _, err := plain.CreateCollection(t.Context(), Collection{Handle: "a", Name: "A"}, json.RawMessage(`{"type": "object"}`)); err != nil {
		t.Fatal(err)
	}
	plain.WaitIndexes()
	if plainRepo.syncs != 0 {
		t.Fatalf("a service without WithIndexSync synchronized %d times", plainRepo.syncs)
	}
	s, repo := newOrdering(t, WithIndexSync())
	repo.syncErr = errors.New("down") // logged, never returned: saving a schema does not wait for indexes
	if _, err := s.CreateCollection(t.Context(), Collection{Handle: "a", Name: "A"}, json.RawMessage(`{"type": "object"}`)); err != nil {
		t.Fatal(err)
	}
	s.WaitIndexes()
	if repo.syncs != 1 {
		t.Fatalf("syncs = %d, want 1 after creating a collection", repo.syncs)
	}
	if err := s.schemaChanged(t.Context(), ErrConflict); !errors.Is(err, ErrConflict) {
		t.Fatalf("schemaChanged(err) = %v, want the error back", err)
	}
}

func TestIncludeParsing(t *testing.T) {
	relations := func(collection string) map[string]relation {
		if collection == "posts" {
			return map[string]relation{"author": {targets: []string{"people"}}}
		}
		return nil
	}
	problems := &QueryError{}
	if got := parseInclude("author,author", "posts", relations, problems); len(got) != 1 || len(problems.Issues) != 0 {
		t.Fatalf("parseInclude() = %v, %v", got, problems.Issues)
	}
	problems = &QueryError{}
	parseInclude("author.nope", "posts", relations, problems)
	parseInclude("author", "posts", nil, problems)
	if len(problems.Issues) != 2 || problems.Issues[0].Code != CodeUnknownRelation {
		t.Fatalf("issues = %v, want two unknown relations", problems.Issues)
	}
}

func TestIncludeReportsRepositoryFailures(t *testing.T) {
	s, repo := newOrdering(t)
	ctx := t.Context()
	people, _ := s.CompileModel(ctx, model.Model{Blueprints: []model.Blueprint{{Key: "k", Fields: []model.Field{{Key: "name", Type: model.Text}}}}})
	posts, _ := s.CompileModel(ctx, model.Model{Blueprints: []model.Blueprint{{Key: "k", Fields: []model.Field{
		{Key: "author", Type: model.Reference, To: []string{"people", "ghosts"}, Multiple: true}}}}})
	for handle, schema := range map[string]json.RawMessage{"people": people, "posts": posts} {
		if _, err := s.CreateCollection(ctx, Collection{Handle: handle, Name: handle}, schema); err != nil {
			t.Fatal(err)
		}
	}
	const id = "00000000-0000-4000-8000-000000000001"
	// Stored data the schema would refuse today: the walk reads only what is an ID, once.
	repo.entries["p"] = Entry{ID: "p", Collection: "posts", Slug: "p", Data: json.RawMessage(`{"author": ["` + id + `", "not-an-id", "` + id + `"]}`)}
	down := errors.New("down")
	repo.byID = func(ids []string) ([]Entry, error) {
		if !slices.Equal(ids, []string{id}) {
			t.Errorf("IDs asked for = %v, want the one valid ID once", ids)
		}
		return nil, down
	}
	if _, err := s.Entries(ctx, "posts", QueryParams{Include: "author"}); !errors.Is(err, down) {
		t.Fatalf("Entries() = %v, want the repository's error", err)
	}
	// A target collection that does not exist is no relation; a failing schema read is an error.
	if _, err := s.Entries(ctx, "posts", QueryParams{Include: "author.name"}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("include through a field no target has = %v, want ErrInvalidQuery", err)
	}
	repo.byID = func(ids []string) ([]Entry, error) { return nil, nil }
	big := make([]string, MaxIncluded+1)
	for i := range big {
		big[i] = "00000000-0000-4000-8000-" + padded(i)
	}
	raw, _ := json.Marshal(map[string]any{"author": big})
	repo.entries["big"] = Entry{ID: "big", Collection: "posts", Slug: "big", Data: raw}
	var q *QueryError
	if _, err := s.Entries(ctx, "posts", QueryParams{Include: "author"}); !errors.As(err, &q) || q.Issues[0].Code != CodeIncludeTooLarge {
		t.Fatalf("Entries() = %v, want include_too_large", err)
	}
}

func padded(i int) string {
	const digits = "0123456789"
	out := []byte("000000000000")
	for n := len(out) - 1; i > 0; n-- {
		out[n] = digits[i%10]
		i /= 10
	}
	return string(out)
}

func TestBuildIndexesCatchesUp(t *testing.T) {
	s, repo := newOrdering(t, WithIndexSync())
	s.BuildIndexes(t.Context())
	s.WaitIndexes()
	if repo.syncs != 1 {
		t.Fatalf("syncs = %d, want 1", repo.syncs)
	}
}

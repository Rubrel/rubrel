package content

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// The ADR 0011 query grammar: parsing, checking against the collection's JSON Schema, cost limits and
// signed cursors. SQL semantics are tested on PostgreSQL in core/content/postgres.

const querySchema = `{"type": "object", "properties": {
	"title": {"type": "string"}, "pages": {"type": "integer"}, "price": {"type": "number"},
	"draft": {"type": "boolean"}, "tags": {"type": "array"}, "meta": {"type": "object"},
	"any": {"type": ["string", "number"]}, "odd": {"type": "null"}}}`

func queryService(t *testing.T) (*Service, *memoryRepo) {
	t.Helper()
	s, repo := newService(t)
	if _, err := s.CreateCollection(t.Context(), Collection{Handle: "books", Name: "Books"}, json.RawMessage(querySchema)); err != nil {
		t.Fatal(err)
	}
	return s, repo
}

func issuesOf(t *testing.T, err error) map[string]string {
	t.Helper()
	var invalid *QueryError
	if !errors.Is(err, ErrInvalidQuery) || !errors.As(err, &invalid) {
		t.Fatalf("error = %v, want a *QueryError", err)
	}
	issues := map[string]string{}
	for _, issue := range invalid.Issues {
		issues[issue.Pointer] = issue.Code
	}
	return issues
}

func TestQueryProblemsAreReportedWithPointerAndCode(t *testing.T) {
	s, _ := queryService(t)
	tooMany := `{"or": [` + strings.Repeat(`{"pages": 1},`, MaxConditions) + `{"pages": 1}]}`
	cases := map[string]struct {
		params        QueryParams
		pointer, code string
	}{
		"not JSON":              {QueryParams{Filter: `{"title":`}, "/filter", CodeMalformed},
		"not an object":         {QueryParams{Filter: `[1]`}, "/filter", CodeMalformed},
		"trailing data":         {QueryParams{Filter: `{} {}`}, "/filter", CodeMalformed},
		"too long":              {QueryParams{Filter: `{"title": "` + strings.Repeat("x", maxFilterBytes) + `"}`}, "/filter", CodeMalformed},
		"unknown field":         {QueryParams{Filter: `{"nope": 1}`}, "/filter/nope", CodeUnknownField},
		"unknown nested field":  {QueryParams{Filter: `{"meta.nope": 1}`}, "/filter/meta.nope", CodeUnknownField},
		"wrong value type":      {QueryParams{Filter: `{"pages": "many"}`}, "/filter/pages", CodeInvalidValue},
		"fractional integer":    {QueryParams{Filter: `{"pages": 1.5}`}, "/filter/pages", CodeInvalidValue},
		"number as string":      {QueryParams{Filter: `{"price": {"gt": "1"}}`}, "/filter/price/gt", CodeInvalidValue},
		"operator for type":     {QueryParams{Filter: `{"draft": {"gt": true}}`}, "/filter/draft/gt", CodeUnsupportedOperator},
		"unknown operator":      {QueryParams{Filter: `{"title": {"like": "x"}}`}, "/filter/title/like", CodeUnsupportedOperator},
		"near not available":    {QueryParams{Filter: `{"title": {"near": "x"}}`}, "/filter/title/near", CodeUnsupportedOperator},
		"exists needs boolean":  {QueryParams{Filter: `{"meta": {"exists": 1}}`}, "/filter/meta/exists", CodeInvalidValue},
		"in needs an array":     {QueryParams{Filter: `{"pages": {"in": 1}}`}, "/filter/pages/in", CodeInvalidValue},
		"in with a wrong value": {QueryParams{Filter: `{"pages": {"in": [1, "2"]}}`}, "/filter/pages/in", CodeInvalidValue},
		"between needs two":     {QueryParams{Filter: `{"pages": {"between": [1]}}`}, "/filter/pages/between", CodeInvalidValue},
		"array contains value":  {QueryParams{Filter: `{"tags": {"contains": [1]}}`}, "/filter/tags/contains", CodeInvalidValue},
		"any takes scalars":     {QueryParams{Filter: `{"any": {"x": 1}}`}, "/filter/any/x", CodeUnsupportedOperator},
		"bad time":              {QueryParams{Filter: `{"created_at": {"gt": "yesterday"}}`}, "/filter/created_at/gt", CodeInvalidValue},
		"bad ID":                {QueryParams{Filter: `{"id": "42"}`}, "/filter/id", CodeInvalidValue},
		"empty or":              {QueryParams{Filter: `{"or": []}`}, "/filter/or", CodeMalformed},
		"not takes an object":   {QueryParams{Filter: `{"not": [1]}`}, "/filter/not", CodeMalformed},
		"escaped pointer":       {QueryParams{Filter: `{"a/b~c": 1}`}, "/filter/a~1b~0c", CodeUnknownField},
		"too many conditions":   {QueryParams{Filter: tooMany}, "/filter", CodeTooManyConditions},
		"sort on unknown field": {QueryParams{Sort: "nope"}, "/sort/0", CodeUnknownField},
		"sort on data field":    {QueryParams{Sort: "slug,-title"}, "/sort/1", CodeNotSortable},
		"sort twice":            {QueryParams{Sort: "slug,-slug"}, "/sort/1", CodeMalformed},
		"too many sort keys":    {QueryParams{Sort: "slug,created_at,updated_at,id"}, "/sort", CodeTooManySortKeys},
		"unknown field in set":  {QueryParams{Fields: "title,nope"}, "/fields/1", CodeUnknownField},
		"include a relation":    {QueryParams{Include: "author"}, "/include/0", CodeUnknownRelation},
		"include too deep":      {QueryParams{Include: "a.b.c.d"}, "/include/0", CodeIncludeTooDeep},
		"bad locale":            {QueryParams{Locale: "French!"}, "/locale", CodeInvalidValue},
		"resolve unknown":       {QueryParams{Resolve: "styles,links"}, "/resolve/1", CodeInvalidValue},
		"page too large":        {QueryParams{PageSize: MaxPageSize + 1}, "/page/size", CodePageSizeOutOfRange},
		"negative page":         {QueryParams{PageSize: -1}, "/page/size", CodePageSizeOutOfRange},
		"forged cursor":         {QueryParams{After: "eyJ9.c2ln"}, "/page/after", CodeInvalidCursor},
		"cursor without mac":    {QueryParams{After: "abc"}, "/page/after", CodeInvalidCursor},
		"cursor not base64":     {QueryParams{After: "!!.!!"}, "/page/after", CodeInvalidCursor},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := s.Entries(t.Context(), "books", tc.params)
			if got := issuesOf(t, err); got[tc.pointer] != tc.code {
				t.Fatalf("issues = %v, want %s at %s", got, tc.code, tc.pointer)
			}
			if !strings.Contains(err.Error(), tc.pointer+": ") {
				t.Fatalf("Error() = %q, want the pointer", err.Error())
			}
		})
	}
}

func TestValidQueriesReachTheRepository(t *testing.T) {
	s, repo := queryService(t)
	valid := []QueryParams{
		{Filter: `{"title": "Dune", "pages": {"gte": 100, "lt": 900}, "or": [{"draft": false}, {"not": {"tags": {"contains": "x"}}}]}`},
		{Filter: `{"price": {"between": [1, 2.5]}, "any": {"in": ["a", 1]}, "odd": {"exists": false}}`},
		{Filter: `{"id": {"in": ["0d3f9a3c-6a52-4c3e-9d5e-0e7f1c2b3a4d"]}, "updated_at": {"lt": "2026-01-01T00:00:00Z"}}`},
		{Filter: "  "},
		{Filter: `{"title": {"contains": "du"}, "meta": {"exists": true}}`, Sort: "slug,-updated_at", Fields: "title,slug", Locale: "fr", PageSize: 5},
	}
	for _, p := range valid {
		if _, err := s.Entries(t.Context(), "books", p); err != nil {
			t.Fatalf("Entries(%+v) = %v, want nil", p, err)
		}
	}
	q := repo.lastQuery
	if q.Collection != "books" || q.Locale != "fr" || q.Limit != 6 || len(q.Sort) != 2 || !q.Sort[1].Descending {
		t.Fatalf("query reaching the repository = %+v; want locale fr, 5+1 entries, two sort keys", q)
	}
	if c := q.Filter.Filters[0].Condition; c.Field != "meta" || c.Kind != KindObject || c.Op != Exists {
		t.Fatalf("first condition = %+v, want meta exists, resolved as an object", c)
	}
	if _, err := s.Entries(t.Context(), "missing", QueryParams{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Entries(missing) = %v, want ErrNotFound", err)
	}
}

func TestPagesCarryASignedCursor(t *testing.T) {
	s, _ := queryService(t)
	ctx := t.Context()
	for _, slug := range []string{"a", "b", "c"} {
		if _, err := s.CreateEntry(ctx, Entry{Collection: "books", Slug: slug, Data: json.RawMessage(`{"title": "T", "pages": 3}`)}); err != nil {
			t.Fatal(err)
		}
	}
	first, err := s.Entries(ctx, "books", QueryParams{PageSize: 2, Fields: "slug"})
	if err != nil || len(first.Entries) != 2 || first.Next == "" || string(first.Entries[0].Data) != `{}` {
		t.Fatalf("first page = %+v, %v; want 2 entries projected on slug, and a cursor", first, err)
	}
	last, err := s.Entries(ctx, "books", QueryParams{PageSize: 2, After: first.Next})
	if err != nil || len(last.Entries) != 1 || last.Next != "" {
		t.Fatalf("last page = %+v, %v; want 1 entry and no cursor", last, err)
	}
	other := NewService(nil, WithCursorKey([]byte("another key")))
	if _, err := other.cursors.decode(first.Next, defaultSorts[SortByDate]); err == nil {
		t.Fatal("a cursor signed with another key was accepted")
	}
	tampered := "e30" + first.Next[strings.Index(first.Next, "."):]
	if _, err := s.Entries(ctx, "books", QueryParams{After: tampered}); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("tampered cursor = %v, want ErrInvalidQuery", err)
	}
}

func TestFieldsProjectEntries(t *testing.T) {
	s, _ := queryService(t)
	ctx := t.Context()
	all, err := s.Fields(ctx, "books", "")
	if err != nil || !all.Includes("anything") {
		t.Fatalf("Fields(\"\") = %+v, %v; want every field", all, err)
	}
	some, err := s.Fields(ctx, "books", " title , created_at ")
	if err != nil || !some.Includes("title") || !some.Includes("id") || some.Includes("slug") {
		t.Fatalf("Fields() = %+v, %v", some, err)
	}
	e := Entry{Data: json.RawMessage(`{"title": "T", "pages": 3}`)}
	if got := some.Project(e); string(got.Data) != `{"title":"T"}` {
		t.Fatalf("Project() = %s, want the title only", got.Data)
	}
	if got := some.Project(Entry{Data: json.RawMessage(`[]`)}); string(got.Data) != `[]` {
		t.Fatalf("Project(non-object) = %s, want it unchanged", got.Data)
	}
	if _, err := s.Fields(ctx, "books", "nope"); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("Fields(nope) = %v, want ErrInvalidQuery", err)
	}
	if _, err := s.Fields(ctx, "missing", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Fields(missing collection) = %v, want ErrNotFound", err)
	}
	if !IsSystemField("slug") || IsSystemField("title") {
		t.Fatal("IsSystemField() is wrong")
	}
}

func TestEntriesAreScopedToTheirCollection(t *testing.T) {
	s, _ := queryService(t)
	ctx := t.Context()
	e, err := s.CreateEntry(ctx, Entry{Collection: "articles", Slug: "x", Data: json.RawMessage(`{"title": "X"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Entry(ctx, "books", e.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Entry() through another collection = %v, want ErrNotFound", err)
	}
	if _, err := s.UpdateEntry(ctx, Entry{Collection: "books", ID: e.ID, Data: e.Data}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateEntry() through another collection = %v, want ErrNotFound", err)
	}
	if err := s.DeleteEntry(ctx, "books", e.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("DeleteEntry() through another collection = %v, want ErrNotFound", err)
	}
}

func TestCollectionsCanBeUpdatedAndDeleted(t *testing.T) {
	s, _ := queryService(t)
	ctx := t.Context()
	c, err := s.UpdateCollection(ctx, Collection{Handle: "books", Name: "Library"})
	if err != nil || c.Name != "Library" || c.Sort != SortByDate {
		t.Fatalf("UpdateCollection() = %+v, %v; want the new name and the kept sort mode", c, err)
	}
	if _, err := s.UpdateCollection(ctx, Collection{Handle: "books"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("UpdateCollection() without a name = %v, want ErrInvalid", err)
	}
	if _, err := s.UpdateCollection(ctx, Collection{Handle: "missing", Name: "X"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateCollection(missing) = %v, want ErrNotFound", err)
	}
	if rev, err := s.CurrentSchema(ctx, "books"); err != nil || rev.Version != 1 || string(rev.Schema) != querySchema {
		t.Fatalf("CurrentSchema() = %+v, %v", rev, err)
	}
	if _, err := s.CurrentSchema(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("CurrentSchema(missing) = %v, want ErrNotFound", err)
	}
	if err := s.DeleteCollection(ctx, "books"); err != nil {
		t.Fatalf("DeleteCollection() = %v", err)
	}
}

// Fuzz targets of ADR 0011: the parser and the cursor decoder never panic, whatever the input. The
// seeds run as ordinary tests; the nightly job fuzzes them (docs/specs/Harness.md).
func FuzzParseQuery(f *testing.F) {
	for _, seed := range []string{`{"title": "x"}`, `{"or": [{"pages": {"gt": 1}}, {"not": {"draft": true}}]}`, `{"a": {"b": {}}}`, `[`, `{"tags": {"contains": null}}`} {
		f.Add(seed, "-slug,created_at", "title,slug", "a.b")
	}
	fields := newSchemaFields(json.RawMessage(querySchema))
	signer := newCursorSigner([]byte("key"))
	f.Fuzz(func(t *testing.T, filter, sort, projection, include string) {
		_, _, _ = parseQuery("books", SortByDate, fields, nil, QueryParams{Filter: filter, Sort: sort, Fields: projection, Include: include}, signer)
	})
}

func FuzzDecodeCursor(f *testing.F) {
	signer := newCursorSigner([]byte("key"))
	valid := signer.encode(defaultSorts[SortByDate], Entry{ID: "1", Slug: "a"})
	for _, seed := range []string{valid, "", ".", "e30.", valid + "x"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		if c, err := signer.decode(raw, defaultSorts[SortByDate]); err == nil && raw != valid && c.ID == "" {
			t.Fatalf("decode(%q) accepted a cursor without an ID", raw)
		}
	})
}

func TestCursorValuesAndPaths(t *testing.T) {
	e := Entry{Slug: "s", UpdatedAt: time.Date(2026, 12, 11, 10, 0, 0, 5000, time.FixedZone("CET", 3600))}
	if got := sortValue("updated_at", e); got != "2026-12-11T09:00:00.000005Z" {
		t.Fatalf("sortValue(updated_at) = %q, want UTC with microseconds", got)
	}
	if got := sortValue("slug", e); got != "s" {
		t.Fatalf("sortValue(slug) = %q", got)
	}
	if got := (Condition{Field: "author.name"}).Path(); len(got) != 2 || got[1] != "name" {
		t.Fatalf("Path() = %v", got)
	}
}

// Spec: ADR-0011 amended by ADR-0042 (resolve=styles): the parameter is part of the grammar, and an
// unknown value is an error, never ignored.
func TestResolveStylesIsPartOfTheGrammar(t *testing.T) {
	s, _ := queryService(t)
	for raw, want := range map[string]bool{"": false, "styles": true, " styles ": true, "styles,styles": true} {
		page, err := s.Entries(t.Context(), "books", QueryParams{Resolve: raw})
		if err != nil || page.Resolve.Styles != want {
			t.Errorf("%q: %+v %v", raw, page.Resolve, err)
		}
		if r, err := ParseResolve(raw); err != nil || r.Styles != want {
			t.Errorf("ParseResolve(%q): %+v %v", raw, r, err)
		}
	}
	if _, err := ParseResolve("styles,nope"); !errors.Is(err, ErrInvalidQuery) {
		t.Errorf("an unknown resolution is an invalid query: %v", err)
	}
}

// Micro-benchmarks of the request path, compared with the base branch by `make bench-check`
// (docs/specs/Harness.md: a regression of more than 10% is rejected).
func BenchmarkParseQuery(b *testing.B) {
	fields := newSchemaFields(json.RawMessage(querySchema))
	signer := newCursorSigner([]byte("key"))
	params := QueryParams{
		Filter: `{"or": [{"pages": {"gt": 1}}, {"not": {"draft": true}}], "title": "x"}`,
		Sort:   "-slug,created_at", Fields: "title,slug",
	}
	for b.Loop() {
		if _, _, err := parseQuery("books", SortByDate, fields, nil, params, signer); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecodeCursor(b *testing.B) {
	signer := newCursorSigner([]byte("key"))
	cursor := signer.encode(defaultSort(SortByDate), Entry{ID: "1", Slug: "a"})
	for b.Loop() {
		if _, err := signer.decode(cursor, defaultSort(SortByDate)); err != nil {
			b.Fatal(err)
		}
	}
}

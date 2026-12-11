package postgres

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/rubrel/rubrel/core/content"
)

// The ADR 0011 query grammar compiled to SQL and run on PostgreSQL, through the service (F-CONT-01).

const bookSchema = `{"type": "object", "properties": {
	"title": {"type": "string"}, "pages": {"type": "integer"}, "price": {"type": ["number", "null"]},
	"draft": {"type": "boolean"}, "tags": {"type": "array", "items": {"type": "string"}},
	"author": {"type": "object", "properties": {"name": {"type": "string"}}}, "extra": {}}}`

func bookService(t *testing.T) *content.Service {
	t.Helper()
	s := content.NewService(NewRepository(testDB(t)), content.WithCursorKey([]byte("test cursor key")))
	ctx := t.Context()
	if _, err := s.CreateCollection(ctx, content.Collection{Handle: "books", Name: "Books"}, json.RawMessage(bookSchema)); err != nil {
		t.Fatal(err)
	}
	books := []struct{ slug, locale, data string }{
		{"dune", "en", `{"title": "Dune", "pages": 412, "price": 9.5, "draft": false, "tags": ["sf", "classic"], "author": {"name": "Frank Herbert"}}`},
		{"emma", "en", `{"title": "Emma", "pages": 474, "price": 7, "draft": true, "tags": ["classic"], "author": {"name": "Jane Austen"}}`},
		{"ubik", "en", `{"title": "Ubik", "pages": 202, "draft": false, "tags": ["sf"], "author": {"name": "Philip K. Dick"}}`},
		{"dune", "fr", `{"title": "Dune (fr)", "pages": 800, "price": null, "draft": false}`},
	}
	for _, b := range books {
		e := content.Entry{Collection: "books", Slug: b.slug, Locale: b.locale, Data: json.RawMessage(b.data)}
		if _, err := s.CreateEntry(ctx, e); err != nil {
			t.Fatalf("CreateEntry(%s) = %v", b.slug, err)
		}
	}
	return s
}

func slugsOf(page content.Page) []string {
	var slugs []string
	for _, e := range page.Entries {
		slugs = append(slugs, e.Slug+"/"+e.Locale)
	}
	return slugs
}

func TestFiltersOnPostgres(t *testing.T) {
	s := bookService(t)
	cases := map[string]struct {
		filter string
		want   []string
	}{
		"bare value is eq":        {`{"title": "Dune"}`, []string{"dune/en"}},
		"nested path eq":          {`{"author.name": "Jane Austen"}`, []string{"emma/en"}},
		"ne includes missing":     {`{"price": {"ne": 7}}`, []string{"dune/en", "dune/fr", "ubik/en"}},
		"in":                      {`{"pages": {"in": [202, 474]}}`, []string{"emma/en", "ubik/en"}},
		"range on numbers":        {`{"pages": {"gt": 300, "lte": 474}}`, []string{"dune/en", "emma/en"}},
		"gte and lt":              {`{"pages": {"gte": 412, "lt": 800}}`, []string{"dune/en", "emma/en"}},
		"between":                 {`{"pages": {"between": [400, 500]}}`, []string{"dune/en", "emma/en"}},
		"string contains":         {`{"title": {"contains": "DUN"}}`, []string{"dune/en", "dune/fr"}},
		"array contains":          {`{"tags": {"contains": "sf"}}`, []string{"dune/en", "ubik/en"}},
		"exists true":             {`{"price": {"exists": true}}`, []string{"dune/en", "dune/fr", "emma/en"}},
		"exists false":            {`{"tags": {"exists": false}}`, []string{"dune/fr"}},
		"boolean":                 {`{"draft": true}`, []string{"emma/en"}},
		"any-typed field":         {`{"extra": {"exists": true}}`, nil},
		"or":                      {`{"or": [{"title": "Ubik"}, {"pages": 474}]}`, []string{"emma/en", "ubik/en"}},
		"not":                     {`{"not": {"draft": false}}`, []string{"emma/en"}},
		"and with implicit and":   {`{"and": [{"draft": false}], "tags": {"contains": "classic"}}`, []string{"dune/en"}},
		"system field":            {`{"slug": {"in": ["ubik", "emma"]}}`, []string{"emma/en", "ubik/en"}},
		"system field contains":   {`{"slug": {"contains": "UN"}}`, []string{"dune/en", "dune/fr"}},
		"system field compare":    {`{"slug": {"gt": "emma"}, "locale": "en"}`, []string{"ubik/en"}},
		"system time between":     {`{"created_at": {"between": ["2000-01-01T00:00:00Z", "2999-01-01T00:00:00Z"]}}`, []string{"dune/en", "dune/fr", "emma/en", "ubik/en"}},
		"string range is lexical": {`{"title": {"lt": "E"}}`, []string{"dune/en", "dune/fr"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			page, err := s.Entries(t.Context(), "books", content.QueryParams{Filter: tc.filter, Sort: "slug,-created_at"})
			if err != nil {
				t.Fatalf("Entries() = %v", err)
			}
			got := slugsOf(page)
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("filter %s = %v, want %v", tc.filter, got, tc.want)
			}
		})
	}
}

func TestLocaleAndSparseFieldsOnPostgres(t *testing.T) {
	s := bookService(t)
	page, err := s.Entries(t.Context(), "books", content.QueryParams{Locale: "fr", Fields: "title,slug"})
	if err != nil || len(page.Entries) != 1 || string(page.Entries[0].Data) != `{"title":"Dune (fr)"}` {
		t.Fatalf("Entries(locale fr, fields) = %+v, %v; want the French entry with its title only", page, err)
	}
	if !page.Fields.Includes("slug") || page.Fields.Includes("created_at") || !page.Fields.Includes("id") {
		t.Fatalf("Fields = %+v, want slug and id only", page.Fields)
	}
}

// Cursor pagination walks every entry exactly once, in order, whatever the sort keys' directions.
func TestCursorPaginationOnPostgres(t *testing.T) {
	s := bookService(t)
	ctx := t.Context()
	for _, sort := range []string{"", "slug", "-slug,created_at", "-updated_at"} {
		var walked []string
		params := content.QueryParams{Sort: sort, PageSize: 1}
		for range 10 {
			page, err := s.Entries(ctx, "books", params)
			if err != nil {
				t.Fatalf("sort %q: Entries() = %v", sort, err)
			}
			walked = append(walked, slugsOf(page)...)
			if page.Next == "" {
				break
			}
			params.After = page.Next
		}
		all, _ := s.Entries(ctx, "books", content.QueryParams{Sort: sort})
		if !slices.Equal(walked, slugsOf(all)) || len(walked) != 4 {
			t.Fatalf("sort %q: pages walked %v, want %v", sort, walked, slugsOf(all))
		}
	}
	first, _ := s.Entries(ctx, "books", content.QueryParams{Sort: "slug", PageSize: 2})
	_, err := s.Entries(ctx, "books", content.QueryParams{Sort: "-slug", After: first.Next})
	if !errors.Is(err, content.ErrInvalidQuery) {
		t.Fatalf("cursor reused with another sort order = %v, want ErrInvalidQuery", err)
	}
}

func TestCollectionsCanBeUpdatedAndDeletedOnPostgres(t *testing.T) {
	s := bookService(t)
	ctx := t.Context()
	c, err := s.UpdateCollection(ctx, content.Collection{Handle: "books", Name: "Library", Icon: "book"})
	if err != nil || c.Name != "Library" || c.Icon != "book" || c.Sort != content.SortByDate {
		t.Fatalf("UpdateCollection() = %+v, %v", c, err)
	}
	if _, err := s.UpdateCollection(ctx, content.Collection{Handle: "missing", Name: "X"}); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("UpdateCollection(missing) = %v, want ErrNotFound", err)
	}
	if err := s.DeleteCollection(ctx, "books"); !errors.Is(err, content.ErrConflict) {
		t.Fatalf("DeleteCollection() with entries = %v, want ErrConflict", err)
	}
	page, _ := s.Entries(ctx, "books", content.QueryParams{})
	for _, e := range page.Entries {
		if err := s.DeleteEntry(ctx, "books", e.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteCollection(ctx, "books"); err != nil {
		t.Fatalf("DeleteCollection() with only trashed entries = %v", err)
	}
	if err := s.DeleteCollection(ctx, "books"); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("second DeleteCollection() = %v, want ErrNotFound", err)
	}
}

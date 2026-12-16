package search

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/permission"
)

// F-RECH-02: who searches where, the typo fallback, the fusion with meaning and the cache. The index
// itself is tested against PostgreSQL in core/content/postgres.

type fakeIndex struct {
	hits []Hit
	// ranked, when set, are the IDs a search by words finds, in order; Lookup knows every hit.
	ranked []string
	counts map[string]int
	typos  map[string]int // what a search by typos counts
	asked  []Request
	lookup []string
	err    error
}

func (f *fakeIndex) Find(_ context.Context, r Request) ([]Hit, error) {
	f.asked = append(f.asked, r)
	if f.err != nil {
		return nil, f.err
	}
	var out []Hit
	for _, h := range f.hits {
		if f.ranked != nil && !slices.Contains(f.ranked, h.ID) {
			continue
		}
		if slices.ContainsFunc(r.Scopes, func(s Scope) bool { return s.Collection == h.Collection }) {
			out = append(out, h)
		}
	}
	return out[min(r.Offset, len(out)):min(r.Offset+r.Limit, len(out))], nil
}

func (f *fakeIndex) Count(_ context.Context, r Request) (map[string]int, error) {
	f.asked = append(f.asked, r)
	switch {
	case f.err != nil:
		return nil, f.err
	case r.Fuzzy:
		return f.typos, nil
	}
	return f.counts, nil
}

func (f *fakeIndex) Lookup(_ context.Context, _ Request, ids []string) ([]Hit, error) {
	f.lookup = ids
	var out []Hit
	for _, h := range f.hits {
		if slices.Contains(ids, h.ID) {
			out = append(out, h)
		}
	}
	return out, f.err
}

type fakeScopes struct {
	scopes []content.SearchScope
	err    error
}

func (f fakeScopes) SearchScopes(context.Context) ([]content.SearchScope, error) {
	return f.scopes, f.err
}

type fakeVectors struct {
	ids   []string
	err   error
	asked atomic.Int32
}

func (f *fakeVectors) Similar(context.Context, string, string, int) ([]string, error) {
	f.asked.Add(1)
	return f.ids, f.err
}

func scope(handle, pattern string, hidden ...string) content.SearchScope {
	return content.SearchScope{Collection: content.Collection{Handle: handle, Name: strings.ToUpper(handle), URLPattern: pattern}, Hidden: hidden}
}

func path(_ content.Locales, pattern, slug, locale string) (string, bool) {
	if pattern == "" || (locale != "en" && !strings.Contains(pattern, "{locale}")) {
		return "", false
	}
	return strings.NewReplacer("{slug}", slug, "{locale}", locale).Replace(pattern), true
}

func hit(id, collection, slug, title string) Hit {
	return Hit{ID: id, Collection: collection, Slug: slug, Locale: "en", Title: title}
}

func newService(index *fakeIndex, scopes ...content.SearchScope) *Service {
	return &Service{Index: index, Scopes: fakeScopes{scopes: scopes}, Path: path, DefaultLocale: "en"}
}

func TestSearchChecksAndNormalizesTheQuery(t *testing.T) {
	s := newService(&fakeIndex{})
	for _, q := range []Query{
		{Text: strings.Repeat("a", MaxText+1)},
		{Text: "x", Limit: MaxLimit + 1},
		{Text: "x", Limit: -1},
		{Text: "x", Offset: MaxOffset + 1},
		{Text: "x", Offset: -1},
		{Text: "x", Mode: "magic"},
		{Text: "x", Locale: "en us"},
	} {
		if _, err := s.Search(t.Context(), q); !errors.Is(err, ErrInvalid) {
			t.Errorf("Search(%+v) = %v, want ErrInvalid", q, err)
		}
	}
	q, err := s.Clean(Query{Text: "  two   words \n"})
	if err != nil || q.Text != "two words" || q.Limit != DefaultLimit || q.Locale != "en" || q.Mode != Keyword {
		t.Fatalf("Clean() = %+v, %v", q, err)
	}
	// An empty query asks nothing of the index.
	index := &fakeIndex{}
	res, err := newService(index, scope("articles", "/blog/{slug}")).Search(t.Context(), Query{Text: "   "})
	if err != nil || res.Total != 0 || len(index.asked) != 0 {
		t.Fatalf("Search() of nothing = %+v, %v, asked %d times", res, err, len(index.asked))
	}
}

func TestSearchAddsAddressesFacetsAndHidesTitles(t *testing.T) {
	index := &fakeIndex{
		counts: map[string]int{"articles": 2, "notes": 1},
		hits:   []Hit{hit("1", "articles", "one", "One"), hit("2", "articles", "two", "Two"), hit("3", "notes", "n", "Note")},
	}
	s := newService(index, scope("articles", "/blog/{slug}"), scope("notes", "/notes/{slug}", "title"))
	res, err := s.Search(t.Context(), Query{Text: "x"})
	if err != nil || res.Total != 3 || res.Mode != Keyword || res.Fuzzy {
		t.Fatalf("Search() = %+v, %v", res, err)
	}
	if res.Hits[0].URL != "/blog/one" || res.Hits[2].URL != "/notes/n" || res.Hits[2].Title != "" {
		t.Fatalf("hits = %+v; want addresses, and no title where the caller may not read it", res.Hits)
	}
	if len(res.Facets) != 2 || res.Facets[0] != (Facet{Collection: "articles", Name: "ARTICLES", Count: 2}) {
		t.Fatalf("facets = %+v", res.Facets)
	}
	// A collection filter narrows the hits and the total, and keeps the facets.
	res, err = s.Search(t.Context(), Query{Text: "x", Collection: "notes"})
	if err != nil || res.Total != 1 || len(res.Hits) != 1 || len(res.Facets) != 2 {
		t.Fatalf("filtered Search() = %+v, %v", res, err)
	}
	if res, err = s.Search(t.Context(), Query{Text: "x", Collection: "ghost"}); err != nil || res.Total != 0 || len(res.Hits) != 0 {
		t.Fatalf("a filter on an unknown collection = %+v, %v", res, err)
	}
}

func TestPublicSearchStaysWithinWhatHasAPage(t *testing.T) {
	index := &fakeIndex{counts: map[string]int{"articles": 1, "data": 1}, hits: []Hit{hit("1", "articles", "one", "One"), hit("2", "data", "d", "D")}}
	s := newService(index, scope("articles", "/blog/{slug}"), scope("data", ""))
	res, err := s.Search(t.Context(), Query{Text: "x"})
	if err != nil || len(res.Hits) != 1 || len(res.Facets) != 1 {
		t.Fatalf("anonymous Search() = %+v, %v; want the collection with pages only", res, err)
	}
	// Not localized: nothing of it in another locale.
	if res, err = s.Search(t.Context(), Query{Text: "x", Locale: "fr"}); err != nil || res.Total != 0 {
		t.Fatalf("a locale without pages = %+v, %v", res, err)
	}
	// A known caller searches what they may read, pages or not, and gets no address for what has none.
	ctx := auth.WithPrincipal(t.Context(), auth.UserPrincipal("u1", permission.Compile()))
	res, err = s.Search(ctx, Query{Text: "x"})
	if err != nil || len(res.Hits) != 2 || res.Hits[1].URL != "" {
		t.Fatalf("Search() of a signed-in caller = %+v, %v", res, err)
	}
}

func TestSearchFallsBackToCloseSpellings(t *testing.T) {
	index := &fakeIndex{typos: map[string]int{"articles": 1}, hits: []Hit{hit("1", "articles", "one", "One")}}
	s := newService(index, scope("articles", "/blog/{slug}"))
	res, err := s.Search(t.Context(), Query{Text: "garden"})
	if err != nil || !res.Fuzzy || res.Total != 1 || len(res.Hits) != 1 {
		t.Fatalf("Search() = %+v, %v; want the close spellings", res, err)
	}
	if !index.asked[len(index.asked)-1].Fuzzy {
		t.Fatal("the hits were not asked for by typos")
	}
	// Too short to correct, and no match at all.
	if res, err = s.Search(t.Context(), Query{Text: "ab"}); err != nil || res.Fuzzy || res.Total != 0 || len(res.Hits) != 0 {
		t.Fatalf("a short query = %+v, %v", res, err)
	}
	index.typos = nil
	if res, err = s.Search(t.Context(), Query{Text: "nothing"}); err != nil || !res.Fuzzy || res.Total != 0 || len(res.Hits) != 0 {
		t.Fatalf("no match = %+v, %v", res, err)
	}
}

func TestSearchReportsWhatFails(t *testing.T) {
	boom := errors.New("boom")
	if _, err := newService(&fakeIndex{err: boom}, scope("a", "/a/{slug}")).Search(t.Context(), Query{Text: "x"}); !errors.Is(err, boom) {
		t.Fatalf("an index failure = %v", err)
	}
	s := &Service{Index: &fakeIndex{}, Scopes: fakeScopes{err: boom}, Path: path}
	if _, err := s.Search(t.Context(), Query{Text: "x"}); !errors.Is(err, boom) {
		t.Fatalf("a scope failure = %v", err)
	}
	// Typos fail like words: the count of the second try.
	index := &fakeIndex{counts: nil}
	failing := &failOnTypos{fakeIndex: index, err: boom}
	s = &Service{Index: failing, Scopes: fakeScopes{scopes: []content.SearchScope{scope("a", "/a/{slug}")}}, Path: path, DefaultLocale: "en"}
	if _, err := s.Search(t.Context(), Query{Text: "xyz"}); !errors.Is(err, boom) {
		t.Fatalf("a failure of the search by typos = %v", err)
	}
	// And so does the page of hits once something matched.
	finding := &failOnFind{fakeIndex: &fakeIndex{counts: map[string]int{"a": 1}}, err: boom}
	s = &Service{Index: finding, Scopes: fakeScopes{scopes: []content.SearchScope{scope("a", "/a/{slug}")}}, Path: path, DefaultLocale: "en"}
	if _, err := s.Search(t.Context(), Query{Text: "xyz"}); !errors.Is(err, boom) {
		t.Fatalf("a failure of the page = %v", err)
	}
}

type failOnTypos struct {
	*fakeIndex
	err error
}

func (f *failOnTypos) Count(ctx context.Context, r Request) (map[string]int, error) {
	if r.Fuzzy {
		return nil, f.err
	}
	return f.fakeIndex.Count(ctx, r)
}

type failOnFind struct {
	*fakeIndex
	err error
}

func (f *failOnFind) Find(context.Context, Request) ([]Hit, error) { return nil, f.err }

func TestHybridSearchFusesMeaningAndNeverTrustsIt(t *testing.T) {
	index := &fakeIndex{
		counts: map[string]int{"articles": 2},
		hits:   []Hit{hit("1", "articles", "kw1", "K1"), hit("2", "articles", "kw2", "K2"), hit("3", "articles", "sem", "S")},
		ranked: []string{"1", "2"},
	}
	vectors := &fakeVectors{ids: []string{"3", "2", "draft-id"}}
	s := newService(index, scope("articles", "/blog/{slug}"))
	s.Vectors = vectors

	res, err := s.Search(t.Context(), Query{Text: "meaning", Mode: Hybrid})
	if err != nil || res.Mode != Hybrid {
		t.Fatalf("Search() = %+v, %v", res, err)
	}
	var order []string
	for _, h := range res.Hits {
		order = append(order, h.ID)
	}
	// "2" is on both lists and so leads; "3" is first in meaning, "1" first in words and the keyword
	// ranking leads a tie. The entry the index does not know ("draft-id") never appears.
	if !slices.Equal(order, []string{"2", "1", "3"}) {
		t.Fatalf("fused order = %v", order)
	}
	if !slices.Equal(index.lookup, []string{"3", "draft-id"}) {
		t.Fatalf("looked up %v; want every candidate that keywords did not give, checked by the index", index.lookup)
	}
	if res.Total < 3 {
		t.Fatalf("total = %d", res.Total)
	}
	// A page of the fused list.
	if res, err = s.Search(t.Context(), Query{Text: "meaning", Mode: Hybrid, Limit: 1, Offset: 1}); err != nil || len(res.Hits) != 1 || res.Hits[0].ID != "1" {
		t.Fatalf("a page of the fusion = %+v, %v", res, err)
	}
	if res, err = s.Search(t.Context(), Query{Text: "meaning", Mode: Hybrid, Limit: 5, Offset: 9}); err != nil || len(res.Hits) != 0 {
		t.Fatalf("a page past the end = %+v, %v", res, err)
	}
}

func TestHybridSearchWithoutMeaningIsAKeywordSearch(t *testing.T) {
	index := &fakeIndex{counts: map[string]int{"articles": 1}, hits: []Hit{hit("1", "articles", "kw", "K")}}
	s := newService(index, scope("articles", "/blog/{slug}"))
	res, err := s.Search(t.Context(), Query{Text: "x", Mode: Hybrid})
	if err != nil || res.Mode != Keyword || len(res.Hits) != 1 {
		t.Fatalf("no vector source: Search() = %+v, %v; want the keyword answer, said so", res, err)
	}
	// A source that fails, or an index that fails while fusing, leaves the keyword answer.
	boom := errors.New("provider down")
	for _, v := range []*fakeVectors{{err: boom}} {
		s.Vectors = v
		s.Purge()
		if res, err = s.Search(t.Context(), Query{Text: "x", Mode: Hybrid}); err != nil || res.Mode != Keyword || len(res.Hits) != 1 {
			t.Fatalf("failing source: Search() = %+v, %v", res, err)
		}
	}
	s.Index, s.Vectors = &failOnLookup{fakeIndex: index, err: boom}, &fakeVectors{ids: []string{"zzz"}}
	s.Purge()
	if res, err = s.Search(t.Context(), Query{Text: "x", Mode: Hybrid}); err != nil || res.Mode != Keyword || len(res.Hits) != 1 {
		t.Fatalf("failing lookup: Search() = %+v, %v; want the keyword answer", res, err)
	}
	s.Index = &failOnFind{fakeIndex: index, err: boom}
	s.Purge()
	if _, err = s.Search(t.Context(), Query{Text: "x", Mode: Hybrid}); !errors.Is(err, boom) {
		t.Fatalf("an index that fails on words fails the search: %v", err)
	}
	// A typo search does not call the source: a misspelling has no meaning to look for.
	typo := &fakeIndex{typos: map[string]int{"articles": 1}, hits: index.hits}
	vectors := &fakeVectors{}
	s = newService(typo, scope("articles", "/blog/{slug}"))
	s.Vectors = vectors
	if res, err = s.Search(t.Context(), Query{Text: "gardn", Mode: Hybrid}); err != nil || res.Mode != Keyword || vectors.asked.Load() != 0 {
		t.Fatalf("fuzzy hybrid = %+v, %v, asked %d", res, err, vectors.asked.Load())
	}
}

type failOnLookup struct {
	*fakeIndex
	err error
}

func (f *failOnLookup) Lookup(context.Context, Request, []string) ([]Hit, error) { return nil, f.err }

func TestFuseRanksByReciprocalRank(t *testing.T) {
	if got := Fuse([]string{"a", "b", "c"}, []string{"c", "d"}); !slices.Equal(got, []string{"c", "a", "b", "d"}) {
		t.Fatalf("Fuse() = %v", got)
	}
	if got := Fuse([]string{"a", "b"}, nil); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("Fuse() of one list = %v", got)
	}
	if got := Fuse(); got != nil {
		t.Fatalf("Fuse() of nothing = %v", got)
	}
}

func TestSearchAnswersAreKeptUntilContentChanges(t *testing.T) {
	index := &fakeIndex{counts: map[string]int{"articles": 1}, hits: []Hit{hit("1", "articles", "one", "One")}}
	s := newService(index, scope("articles", "/blog/{slug}"))
	ask := func(text string) {
		t.Helper()
		if _, err := s.Search(t.Context(), Query{Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	ask("x")
	ask("x")
	if n := len(index.asked); n != 2 { // one Count and one Find, once
		t.Fatalf("the index was asked %d times, want 2", n)
	}
	s.Purge()
	ask("x")
	if n := len(index.asked); n != 4 {
		t.Fatalf("after a purge the index was asked %d times, want 4", n)
	}
	// Another caller, another answer.
	s.Scopes = fakeScopes{scopes: []content.SearchScope{scope("articles", "/blog/{slug}", "body")}}
	ask("x")
	if n := len(index.asked); n != 6 {
		t.Fatalf("a caller with a hidden field shared an answer: asked %d times", n)
	}
	// An answer found before a purge and stored after it is dropped.
	epoch := s.cache.generation()
	s.Purge()
	s.cache.put("late", Result{}, epoch)
	if _, ok := s.cache.get("late", time.Hour); ok {
		t.Fatal("an answer from before a purge was kept")
	}
	// Answers expire, and the store is bounded.
	s.cache.put("old", Result{}, s.cache.generation())
	if _, ok := s.cache.get("old", -time.Second); ok {
		t.Fatal("an expired answer was served")
	}
	for i := range maxCached + 1 {
		s.cache.put(string(rune('a'+i%26))+strings.Repeat("k", i), Result{}, s.cache.generation())
	}
	if n := len(s.cache.entries); n > maxCached {
		t.Fatalf("%d answers kept, want at most %d", n, maxCached)
	}
	s.TTL = time.Hour
	if s.ttl() != time.Hour {
		t.Fatal("TTL is not used")
	}
}

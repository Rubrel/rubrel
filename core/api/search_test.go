package api_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/search"
)

// Spec: F-RECH-02, ADR 0076: GET /search over the search service. What the service decides (scopes,
// field rules, published copies) is tested with it; here, the shape of the answer and of the refusals.

type searchIndex struct {
	hits   []search.Hit
	counts map[string]int
	err    error
}

func (i searchIndex) Find(context.Context, search.Request) ([]search.Hit, error) {
	return i.hits, i.err
}
func (i searchIndex) Count(context.Context, search.Request) (map[string]int, error) {
	return i.counts, i.err
}
func (i searchIndex) Lookup(context.Context, search.Request, []string) ([]search.Hit, error) {
	return nil, i.err
}

type searchScopes struct{}

func (searchScopes) SearchScopes(context.Context) ([]content.SearchScope, error) {
	return []content.SearchScope{{Collection: content.Collection{Handle: "articles", Name: "Articles", URLPattern: "/blog/{slug}"}}}, nil
}

func searchHandlers(index searchIndex) *api.Handlers {
	service := &search.Service{Index: index, Scopes: searchScopes{}, DefaultLocale: "en",
		Path: func(_ content.Locales, pattern, slug, _ string) (string, bool) { return "/blog/" + slug, pattern != "" }}
	return api.NewHandlers(nil, nil, api.WithSearch(service))
}

func problemOf(t *testing.T, err error) *problem.Problem {
	t.Helper()
	var p *problem.Problem
	if !errors.As(err, &p) {
		t.Fatalf("error %v is not a problem", err)
	}
	return p
}

func TestSearchAnswersWithHitsFacetsAndAddresses(t *testing.T) {
	when := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	h := searchHandlers(searchIndex{
		counts: map[string]int{"articles": 1},
		hits:   []search.Hit{{ID: "1", Collection: "articles", Slug: "post", Locale: "en", Title: "Post", PublishedAt: when, Snippet: []search.Fragment{{Text: "x", Match: true}}}},
	})
	out, err := h.Search(t.Context(), &api.SearchInput{Q: "  post ", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	b := out.Body
	if b.Query != "post" || b.Locale != "en" || b.Mode != "keyword" || b.Total != 1 || b.Limit != 10 || len(b.Facets) != 1 || len(b.Hits) != 1 {
		t.Fatalf("body = %+v", b)
	}
	if hit := b.Hits[0]; hit.URL != "/blog/post" || hit.Title != "Post" || !hit.PublishedAt.Equal(when) || !hit.Snippet[0].Match {
		t.Fatalf("hit = %+v", hit)
	}
	// Nothing matches: arrays, not null.
	out, err = searchHandlers(searchIndex{}).Search(t.Context(), &api.SearchInput{Q: "x", Limit: 10})
	if err != nil || out.Body.Hits == nil || out.Body.Facets == nil || out.Body.Total != 0 {
		t.Fatalf("an empty answer = %+v, %v", out.Body, err)
	}
}

func TestSearchRefusesWhatItCannotAnswer(t *testing.T) {
	h := searchHandlers(searchIndex{})
	for _, in := range []api.SearchInput{{Q: "x", Limit: 500}, {Q: "x", Offset: 5000}, {Q: "x", Mode: "magic"}, {Q: "x", Locale: "no good"}} {
		_, err := h.Search(t.Context(), &in)
		if p := problemOf(t, err); p.Code != problem.InvalidQuery || p.Status != http.StatusBadRequest {
			t.Errorf("%+v: %+v", in, p)
		}
	}
	_, err := searchHandlers(searchIndex{counts: map[string]int{"articles": 1}, err: errors.New("boom")}).Search(t.Context(), &api.SearchInput{Q: "x"})
	if p := problemOf(t, err); p.Status != http.StatusInternalServerError || p.Detail != "" {
		t.Errorf("an index failure = %+v; want an internal error that tells nothing", p)
	}
	_, err = api.NewHandlers(nil, nil).Search(t.Context(), &api.SearchInput{Q: "x"})
	if p := problemOf(t, err); p.Status != http.StatusNotFound {
		t.Errorf("without a search = %+v", p)
	}
}

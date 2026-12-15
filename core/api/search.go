package api

import (
	"context"
	"errors"
	"time"

	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/search"
)

// Site search (F-RECH-02, ADR 0076). It is public: a request without a token searches what the public
// site shows, and a caller known by a token or a session searches the published copies of what its
// permissions let it read, without the fields it may not see (ADR 0013).

// WithSearch turns on GET /search. Without it the route answers 404.
func WithSearch(service *search.Service) HandlerOption {
	return func(h *Handlers) { h.search = service }
}

// SearchInput is a search.
type SearchInput struct {
	Q          string `query:"q" required:"true" minLength:"1" maxLength:"200" doc:"What to look for: words, \"a phrase\", -excluded and a OR b."`
	Collection string `query:"collection" doc:"Only the entries of this collection; the counts of the others are still told."`
	Locale     string `query:"locale" doc:"Language of the entries; the site's default when left out."`
	Mode       string `query:"mode" enum:"keyword,hybrid" doc:"hybrid also looks for close meanings when the site has configured it; otherwise it is keyword, and the answer says so."`
	Limit      int    `query:"limit" minimum:"1" maximum:"50" default:"10"`
	Offset     int    `query:"offset" minimum:"0" maximum:"500" default:"0"`
}

// SearchHit is one entry found.
type SearchHit struct {
	ID          string            `json:"id"`
	Collection  string            `json:"collection"`
	Slug        string            `json:"slug"`
	Locale      string            `json:"locale"`
	Title       string            `json:"title,omitempty" doc:"The entry's title field; left out when it has none or you may not read it."`
	URL         string            `json:"url,omitempty" doc:"The page of the entry; left out when its collection has no page."`
	Snippet     []search.Fragment `json:"snippet,omitempty" doc:"The passage that matched, as pieces of text; match marks the words searched for."`
	PublishedAt time.Time         `json:"published_at"`
}

// SearchOutput is the answer to a search.
type SearchOutput struct {
	Body struct {
		Query  string         `json:"query"`
		Locale string         `json:"locale"`
		Mode   string         `json:"mode" doc:"How the answer was found: hybrid only when the meaning of the query took part."`
		Fuzzy  bool           `json:"fuzzy" doc:"No word matched: the hits are the closest spellings."`
		Total  int            `json:"total" doc:"Entries that match, within the collection filter."`
		Limit  int            `json:"limit"`
		Offset int            `json:"offset"`
		Hits   []SearchHit    `json:"hits"`
		Facets []search.Facet `json:"facets" doc:"Matches per collection, whatever the collection filter."`
	}
}

// Search searches the published entries the caller may see.
func (h *Handlers) Search(ctx context.Context, in *SearchInput) (*SearchOutput, error) {
	if h.search == nil {
		return nil, Problem(ctx, problem.New(problem.NotFound, ""))
	}
	res, err := h.search.Search(ctx, search.Query{
		Text: in.Q, Collection: in.Collection, Locale: in.Locale, Mode: search.Mode(in.Mode), Limit: in.Limit, Offset: in.Offset,
	})
	if errors.Is(err, search.ErrInvalid) {
		return nil, Problem(ctx, problem.New(problem.InvalidQuery, err.Error()))
	}
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &SearchOutput{}
	b := &out.Body
	b.Query, b.Locale, b.Mode, b.Fuzzy = res.Text, res.Locale, string(res.Mode), res.Fuzzy
	b.Total, b.Limit, b.Offset = res.Total, res.Limit, res.Offset
	b.Hits, b.Facets = make([]SearchHit, 0, len(res.Hits)), res.Facets
	if b.Facets == nil {
		b.Facets = []search.Facet{}
	}
	for _, hit := range res.Hits {
		b.Hits = append(b.Hits, SearchHit{ID: hit.ID, Collection: hit.Collection, Slug: hit.Slug, Locale: hit.Locale,
			Title: hit.Title, URL: hit.URL, Snippet: hit.Snippet, PublishedAt: hit.PublishedAt})
	}
	return out, nil
}

// Package search is the site search (F-RECH-02, ADR 0076, ADR 0027): keywords over the published copy
// of entries, never a draft. The service decides what a caller may search, then asks an Index; the
// index itself is behind an interface, PostgreSQL by default.
//
// Meaning is a second source of candidates behind VectorSource. It is nil by default, so nothing
// leaves the server unless an administrator configures an embedding provider (F-IA-05, AGENTS.md).
package search

import (
	"cmp"
	"context"
	"slices"
	"time"
)

// Mode is how a query is matched.
type Mode string

const (
	// Keyword matches words, then close spellings when no word matches. It needs nothing else.
	Keyword Mode = "keyword"
	// Hybrid fuses the keyword ranking with the entries whose meaning is close to the query. Without a
	// VectorSource it is Keyword, and the result says so.
	Hybrid Mode = "hybrid"
)

// Scope is one collection a caller may search, with what narrows it.
type Scope struct {
	Collection string
	Name       string
	// Pattern is the collection's URL pattern; "" when its entries have no page.
	Pattern string
	// Hidden are the fields the caller may not read: they are neither matched nor quoted.
	Hidden []string
	// Author, when set, limits the caller to the entries this user wrote (own scope, ADR 0013).
	Author string
}

// Request is what an Index is asked: one text over some collections, in one locale.
type Request struct {
	Text   string
	Locale string
	Scopes []Scope
	// Fuzzy matches close spellings of the text instead of its words.
	Fuzzy         bool
	Limit, Offset int
}

// Fragment is a piece of a snippet; Match marks the words that were searched for. A snippet is a list
// of fragments, never markup, so no engine can print a page's text as HTML by mistake.
type Fragment struct {
	Text  string `json:"text"`
	Match bool   `json:"match,omitempty"`
}

// Hit is one published entry that matches.
type Hit struct {
	ID         string
	Collection string
	Slug       string
	Locale     string
	// Title is the entry's "title" field, "" when it has none or the caller may not read it.
	Title       string
	Snippet     []Fragment
	PublishedAt time.Time
	Score       float64
	// URL is the page of the entry, "" when its collection has no page.
	URL string
}

// Index is the store of the search (ADR 0027). Whatever it keeps, it answers about published entries
// that are online now, within the scopes of the request, and about nothing else.
type Index interface {
	// Find returns the best Limit entries after Offset, with a snippet each.
	Find(ctx context.Context, r Request) ([]Hit, error)
	// Count returns how many entries match, by collection handle.
	Count(ctx context.Context, r Request) (map[string]int, error)
	// Lookup returns the entries among ids that are published and within the scopes, without a snippet:
	// whoever proposes ids, such as a VectorSource, is never trusted with what may be shown.
	Lookup(ctx context.Context, r Request, ids []string) ([]Hit, error)
}

// VectorSource finds entries by meaning (F-RECH-02, ADR 0002). It is where the text of a query would
// leave for an embedding provider: nothing is configured by default, and a deployment turns it on
// knowingly (F-IA-05). Its answers are candidates: the service checks each one against the index.
type VectorSource interface {
	// Similar returns the IDs of the entries closest in meaning to text, best first.
	Similar(ctx context.Context, text, locale string, limit int) ([]string, error)
}

// rrfK is the constant of reciprocal rank fusion: a large one keeps a single list from dominating.
const rrfK = 60

// Fuse merges ranked lists of IDs by reciprocal rank fusion: an ID scores the sum of 1/(k+rank) over
// the lists it appears in. Ties keep the order of first appearance, so the keyword ranking leads.
func Fuse(lists ...[]string) []string {
	score := map[string]float64{}
	var order []string
	for _, list := range lists {
		for rank, id := range list {
			if _, seen := score[id]; !seen {
				order = append(order, id)
			}
			score[id] += 1 / float64(rrfK+rank+1)
		}
	}
	slices.SortStableFunc(order, func(a, b string) int { return cmp.Compare(score[b], score[a]) })
	return order
}

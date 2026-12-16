package search

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/content"
)

// Limits of a query. A search is a short page of results, not an export: the sitemap and the content
// API list everything.
const (
	DefaultLimit = 10
	MaxLimit     = 50
	// MaxOffset bounds how deep a visitor pages: deeper pages cost the most and nobody reads them.
	MaxOffset = 500
	// MaxText is the longest query, in characters.
	MaxText = 200
	// minFuzzy is the shortest query worth correcting: a trigram has little to hold on to below it.
	minFuzzy = 3
	// window is how many keyword results enter a fusion with meaning.
	window = 50
)

var localeShape = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{1,8}){0,3}$`)

// ErrInvalid reports a query the service refuses; the error says why.
var ErrInvalid = errors.New("invalid search")

// Scopes says where the caller of a request may search.
type Scopes interface {
	SearchScopes(ctx context.Context) ([]content.SearchScope, error)
}

// Service answers searches. Its zero value is not usable: set Index, Scopes and Path.
type Service struct {
	Index  Index
	Scopes Scopes
	// Path gives the address of an entry under a collection's URL pattern; ok is false when the pattern
	// has no page for that locale. The public site searches only what has one.
	Path func(languages content.Locales, pattern, slug, locale string) (path string, ok bool)
	// Languages are the site's (ADR 0091); nil means DefaultLocale only.
	Languages func(ctx context.Context) (content.Locales, error)
	// DefaultLocale is searched when the query names none.
	DefaultLocale string
	// Vectors finds entries by meaning; nil keeps the search to words.
	Vectors VectorSource
	// TTL is how long an answer is reused, 0 for the default; a content change forgets them at once.
	TTL time.Duration

	cache cache
}

// Query is a search.
type Query struct {
	Text string
	// Collection narrows the hits to one collection; the counts of the others are still told.
	Collection string
	Locale     string
	Mode       Mode
	Limit      int
	Offset     int
}

// Facet counts the matches of one collection.
type Facet struct {
	Collection string `json:"collection"`
	Name       string `json:"name"`
	Count      int    `json:"count"`
}

// Result is the answer to a query.
type Result struct {
	Text       string
	Locale     string
	Collection string
	// Mode is how the answer was found: Hybrid only when meaning took part.
	Mode Mode
	// Fuzzy is set when no word matched and the hits are close spellings.
	Fuzzy  bool
	Total  int
	Limit  int
	Offset int
	Hits   []Hit
	Facets []Facet
}

// Purge forgets the answers kept: call it when published content changes.
func (s *Service) Purge() { s.cache.purge() }

// Clean checks and normalizes a query: the text without surrounding or repeated spaces, the limits
// within their bounds.
func (s *Service) Clean(q Query) (Query, error) {
	q.Text = strings.Join(strings.Fields(q.Text), " ")
	switch {
	case utf8.RuneCountInString(q.Text) > MaxText:
		return q, errInvalid("the query is longer than %d characters", MaxText)
	case q.Limit < 0 || q.Limit > MaxLimit:
		return q, errInvalid("limit must be between 1 and %d", MaxLimit)
	case q.Offset < 0 || q.Offset > MaxOffset:
		return q, errInvalid("offset must be between 0 and %d", MaxOffset)
	case q.Locale != "" && !localeShape.MatchString(q.Locale):
		return q, errInvalid("locale must be a language tag such as en or fr-CA")
	case q.Mode != "" && q.Mode != Keyword && q.Mode != Hybrid:
		return q, errInvalid("mode must be %s or %s", Keyword, Hybrid)
	}
	if q.Limit == 0 {
		q.Limit = DefaultLimit
	}
	if q.Locale == "" {
		q.Locale = s.DefaultLocale
	}
	if q.Mode == "" {
		q.Mode = Keyword
	}
	return q, nil
}

// Search answers a query for the caller of ctx, over published entries only.
func (s *Service) Search(ctx context.Context, q Query) (Result, error) {
	languages, err := s.languages(ctx)
	if err != nil {
		return Result{}, err
	}
	if q.Locale == "" {
		q.Locale = languages.Default
	}
	q, err = s.Clean(q)
	if err != nil || q.Text == "" {
		return Result{Text: q.Text, Locale: q.Locale, Mode: Keyword, Limit: q.Limit, Offset: q.Offset}, err
	}
	scopes, err := s.scopes(ctx, languages, q.Locale)
	if err != nil {
		return Result{}, err
	}
	key, epoch := cacheKey(q, scopes), s.cache.generation()
	if res, ok := s.cache.get(key, s.ttl()); ok {
		return res, nil
	}
	res, err := s.find(ctx, languages, q, scopes)
	if err != nil {
		return Result{}, err
	}
	s.cache.put(key, res, epoch)
	return res, nil
}

func (s *Service) languages(ctx context.Context) (content.Locales, error) {
	if s.Languages != nil {
		return s.Languages(ctx)
	}
	return content.Locales{Default: s.DefaultLocale}, nil
}

func (s *Service) ttl() time.Duration {
	if s.TTL > 0 {
		return s.TTL
	}
	return 30 * time.Second
}

// scopes lists where the caller searches. The public site, which has no principal, searches only the
// collections that have a page in the locale: a hit it cannot link to is of no use to a visitor.
func (s *Service) scopes(ctx context.Context, languages content.Locales, locale string) ([]Scope, error) {
	all, err := s.Scopes.SearchScopes(ctx)
	if err != nil {
		return nil, err
	}
	_, known := auth.PrincipalFrom(ctx)
	var scopes []Scope
	for _, c := range all {
		if _, ok := s.Path(languages, c.Collection.URLPattern, "x", locale); !ok && !known {
			continue
		}
		scopes = append(scopes, Scope{
			Collection: c.Collection.Handle, Name: c.Collection.Name, Pattern: c.Collection.URLPattern,
			Hidden: c.Hidden, Author: c.Author,
		})
	}
	return scopes, nil
}

func (s *Service) find(ctx context.Context, languages content.Locales, q Query, scopes []Scope) (Result, error) {
	res := Result{Text: q.Text, Locale: q.Locale, Collection: q.Collection, Mode: Keyword, Limit: q.Limit, Offset: q.Offset}
	req := Request{Text: q.Text, Locale: q.Locale, Scopes: scopes}
	counts, err := s.count(ctx, &req, &res)
	if err != nil {
		return res, err
	}
	res.Facets = facets(scopes, counts)
	for _, f := range res.Facets {
		if q.Collection == "" || q.Collection == f.Collection {
			res.Total += f.Count
		}
	}
	req.Scopes = only(scopes, q.Collection)
	req.Limit, req.Offset = q.Limit, q.Offset
	if err := s.hits(ctx, q, req, &res); err != nil {
		return res, err
	}
	s.finish(languages, res.Hits, scopes)
	return res, nil
}

// count counts the matches by collection; with none, and enough text to be a misspelling, it counts
// the close ones instead, and marks the request and the result as approximate.
func (s *Service) count(ctx context.Context, req *Request, res *Result) (map[string]int, error) {
	counts, err := s.Index.Count(ctx, *req)
	if err != nil || len(counts) > 0 || utf8.RuneCountInString(req.Text) < minFuzzy {
		return counts, err
	}
	req.Fuzzy, res.Fuzzy = true, true
	return s.Index.Count(ctx, *req)
}

// hits reads the page asked for: by meaning too when a source is configured, and by words alone when
// it is not, fails, or the words are misspelled.
func (s *Service) hits(ctx context.Context, q Query, req Request, res *Result) error {
	if q.Mode == Hybrid && s.Vectors != nil && !res.Fuzzy {
		hits, total, err := s.fuse(ctx, req, res.Total)
		if err == nil {
			res.Hits, res.Total, res.Mode = hits, total, Hybrid
			return nil
		}
		slog.WarnContext(ctx, "search by meaning failed, answering with words", "error", err)
	}
	if res.Total == 0 {
		return nil
	}
	var err error
	res.Hits, err = s.Index.Find(ctx, req)
	return err
}

// fuse ranks the best keyword results with the entries closest in meaning. The candidates meaning
// proposes are looked up in the index, so one that is a draft, deleted or out of the caller's scopes
// never appears.
func (s *Service) fuse(ctx context.Context, r Request, total int) ([]Hit, int, error) {
	similar, err := s.Vectors.Similar(ctx, r.Text, r.Locale, window)
	if err != nil {
		return nil, total, err
	}
	top := r
	top.Limit, top.Offset = window, 0
	keyword, err := s.Index.Find(ctx, top)
	if err != nil {
		return nil, total, err
	}
	known := map[string]Hit{}
	var words []string
	for _, h := range keyword {
		known[h.ID], words = h, append(words, h.ID)
	}
	var extra []string
	for _, id := range similar {
		if _, ok := known[id]; !ok {
			extra = append(extra, id)
		}
	}
	if len(extra) > 0 {
		found, err := s.Index.Lookup(ctx, r, extra)
		if err != nil {
			return nil, total, err
		}
		for _, h := range found {
			known[h.ID] = h
		}
	}
	var fused []Hit
	for _, id := range Fuse(words, similar) {
		if h, ok := known[id]; ok {
			fused = append(fused, h)
		}
	}
	total = max(total, len(fused))
	from := min(r.Offset, len(fused))
	return fused[from:min(from+r.Limit, len(fused))], total, nil
}

// finish gives each hit its address, and withholds the title of a collection that hides it.
func (s *Service) finish(languages content.Locales, hits []Hit, scopes []Scope) {
	for i := range hits {
		h := &hits[i]
		si := slices.IndexFunc(scopes, func(sc Scope) bool { return sc.Collection == h.Collection })
		if si < 0 {
			continue
		}
		if slices.Contains(scopes[si].Hidden, "title") {
			h.Title = ""
		}
		h.URL, _ = s.Path(languages, scopes[si].Pattern, h.Slug, h.Locale)
	}
}

// only keeps the scope of one collection, or all of them for "".
func only(scopes []Scope, collection string) []Scope {
	if collection == "" {
		return scopes
	}
	return slices.DeleteFunc(slices.Clone(scopes), func(sc Scope) bool { return sc.Collection != collection })
}

// facets lists the collections that have matches, in the order of the scopes.
func facets(scopes []Scope, counts map[string]int) []Facet {
	var out []Facet
	for _, sc := range scopes {
		if n := counts[sc.Collection]; n > 0 {
			out = append(out, Facet{Collection: sc.Collection, Name: sc.Name, Count: n})
		}
	}
	return out
}

func errInvalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

// cache keeps recent answers for a short time. Answers depend on who asks, so the key holds the scopes;
// a purge, when published content changes, forgets everything at once. A caller must not change an
// answer it was given.
type cache struct {
	mu      sync.Mutex
	entries map[string]cached
	// epoch counts the purges: an answer found before one and stored after it may be stale, so it is
	// dropped.
	epoch int
}

type cached struct {
	res  Result
	when time.Time
}

// maxCached bounds the answers kept: a visitor can make as many different queries as they like.
const maxCached = 500

func (c *cache) get(key string, ttl time.Duration) (Result, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || time.Since(e.when) > ttl {
		return Result{}, false
	}
	return e.res, true
}

func (c *cache) generation() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.epoch
}

func (c *cache) put(key string, res Result, epoch int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if epoch != c.epoch {
		return
	}
	if c.entries == nil || len(c.entries) >= maxCached {
		c.entries = map[string]cached{}
	}
	c.entries[key] = cached{res: res, when: time.Now()}
}

func (c *cache) purge() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries, c.epoch = nil, c.epoch+1
}

// cacheKey names an answer by the query and by what the caller may search.
func cacheKey(q Query, scopes []Scope) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%s|%s|%s|%d|%d", q.Text, q.Locale, q.Collection, q.Mode, q.Limit, q.Offset)
	for _, sc := range scopes {
		fmt.Fprintf(&b, "|%s,%s,%s", sc.Collection, sc.Author, strings.Join(sc.Hidden, ","))
	}
	return b.String()
}

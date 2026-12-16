package postgres

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/search"
)

// Search is the PostgreSQL index of the site search (ADR 0076). The rows it reads are written by the
// triggers of migration 0010, in the transaction that publishes, unpublishes or deletes an entry; the
// queries still check the entry itself, so an index row is only ever a candidate.
type Search struct{ db *pgxpool.Pool }

// NewSearch returns the search index of a database.
func NewSearch(db *pgxpool.Pool) *Search { return &Search{db: db} }

var _ search.Index = (*Search)(nil)

// live is what keeps an entry in the results: online, not deleted, and not past a planned unpublishing
// that the scheduler has not applied yet (as in selectPublished).
const live = `e.published_revision IS NOT NULL AND e.deleted_at IS NULL AND (e.unpublish_at IS NULL OR e.unpublish_at > now())`

// fuzzyThreshold is how close a title must be to what was typed: trigrams are rough on short words, so
// it is lower than the extension's default of 0.6.
const fuzzyThreshold = "0.45"

// The sentinels around a match in a headline: private-use characters that no page is expected to hold.
const (
	matchStart      = ""
	matchStop       = ""
	headlineOptions = "StartSel=" + matchStart + ", StopSel=" + matchStop + ", MaxFragments=1, MinWords=12, MaxWords=30, ShortWord=2"
)

type matching int

const (
	byWords matching = iota
	byTypos
	byID
)

// query is a statement being built: the locale is $1 and the text $2, whatever the arms.
type query struct {
	args []any
}

func newQuery(r search.Request) *query { return &query{args: []any{r.Locale, r.Text}} }

func (q *query) param(v any) string {
	q.args = append(q.args, v)
	return "$" + strconv.Itoa(len(q.args))
}

// arms is one SELECT per group of scopes that share a rule: the collections that are searched as they
// are in one, and each that hides a field or reads one author's entries in its own. Each returns
// the same columns, so that they are united.
func (q *query) arms(r search.Request, how matching, columns func(vector string) string, ids []string) string {
	var plain []string
	var out []string
	for _, sc := range r.Scopes {
		if len(sc.Hidden) == 0 && sc.Author == "" {
			plain = append(plain, sc.Collection)
			continue
		}
		if how == byTypos && len(sc.Hidden) > 0 {
			continue // the trigram text holds fields the caller may not read
		}
		out = append(out, q.arm(how, columns, ids, "c.handle = "+q.param(sc.Collection), sc))
	}
	if len(plain) > 0 {
		out = append(out, q.arm(how, columns, ids, "c.handle = ANY("+q.param(plain)+")", search.Scope{}))
	}
	return strings.Join(out, "\nUNION ALL\n")
}

func (q *query) arm(how matching, columns func(vector string) string, ids []string, collection string, sc search.Scope) string {
	vector, lateral := "d.vector", ""
	if len(sc.Hidden) > 0 {
		vector = "agg.vector"
		lateral = ` CROSS JOIN LATERAL (SELECT search_vector_agg(f.vector) AS vector FROM search_fields f
			WHERE f.entry_id = d.entry_id AND f.field <> ALL(` + q.param(sc.Hidden) + `)) agg`
	}
	where := []string{"d.locale = $1", live, collection}
	if sc.Author != "" {
		where = append(where, "e.author_id = "+q.param(sc.Author))
	}
	switch how {
	case byWords:
		where = append(where, vector+" @@ w.tsquery")
	case byTypos:
		where = append(where, "w.typed <% d.fuzzy")
	case byID:
		where = append(where, "e.id = ANY("+q.param(ids)+"::uuid[])")
	}
	return `SELECT ` + columns(vector) + `
		FROM (SELECT websearch_to_tsquery(search_config($1), $2) AS tsquery, lower(unaccent($2)) AS typed) w
		CROSS JOIN search_documents d
		JOIN entries e ON e.id = d.entry_id AND e.published_revision = d.revision
		JOIN schema_definitions c ON c.id = d.collection_id` + lateral + `
		WHERE ` + strings.Join(where, " AND ")
}

// withTransaction runs f; a search by typos lowers the trigram threshold for its transaction only.
func (s *Search) withTransaction(ctx context.Context, how matching, f func(pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if how == byTypos {
			if _, err := tx.Exec(ctx, `SELECT set_config('pg_trgm.word_similarity_threshold', $1, true)`, fuzzyThreshold); err != nil {
				return err
			}
		}
		return f(tx)
	})
}

func matchingOf(r search.Request) matching {
	if r.Fuzzy {
		return byTypos
	}
	return byWords
}

// Count implements search.Index.
func (s *Search) Count(ctx context.Context, r search.Request) (map[string]int, error) {
	how := matchingOf(r)
	q := newQuery(r)
	union := q.arms(r, how, func(string) string { return "c.handle AS handle" }, nil)
	counts := map[string]int{}
	if union == "" {
		return counts, nil
	}
	// The statement is assembled from fixed fragments and numbered placeholders (query.arm); every value,
	// the caller's included, travels as an argument.
	statement := `SELECT handle, count(*) FROM (` + union + `) m GROUP BY handle`
	err := s.withTransaction(ctx, how, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, statement, q.args...)
		var handle string
		var n int
		_, err := pgx.ForEachRow(rows, []any{&handle, &n}, func() error {
			counts[handle] = n
			return nil
		})
		return err
	})
	return counts, err
}

// titled reads the title of the hits that were kept, not of every match: the published data of an entry
// is large, and ranking ten thousand matches would read it ten thousand times.
func titled(kept string) string {
	return `SELECT m.id, m.handle, m.slug, m.locale,
			CASE WHEN jsonb_typeof(e.published_data -> 'title') = 'string' THEN e.published_data ->> 'title' ELSE '' END,
			m.published_at, m.rank
		FROM (` + kept + `) m JOIN entries e ON e.id = m.uid
		ORDER BY m.rank DESC, m.published_at DESC, m.id`
}

// hitColumns are what a hit is made of (but its title); the rank is what the order is by.
func hitColumns(rank string) func(string) string {
	return func(vector string) string {
		return `e.id AS uid, e.id::text AS id, c.handle AS handle, e.published_slug AS slug, e.published_locale AS locale,
			e.published_at AS published_at, ` + strings.ReplaceAll(rank, "{vector}", vector) + `::float8 AS rank`
	}
}

const (
	wordsRank = `ts_rank_cd({vector}, w.tsquery, 1)`
	typosRank = `word_similarity(w.typed, d.fuzzy)`
)

// Find implements search.Index.
func (s *Search) Find(ctx context.Context, r search.Request) ([]search.Hit, error) {
	how, rank := byWords, wordsRank
	if r.Fuzzy {
		how, rank = byTypos, typosRank
	}
	q := newQuery(r)
	union := q.arms(r, how, hitColumns(rank), nil)
	if union == "" {
		return nil, nil
	}
	kept := `SELECT * FROM (` + union + `) u ORDER BY rank DESC, published_at DESC, id LIMIT ` + q.param(r.Limit) + ` OFFSET ` + q.param(r.Offset)
	return s.hits(ctx, how, r, titled(kept), q.args)
}

var uuidShape = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Lookup implements search.Index.
func (s *Search) Lookup(ctx context.Context, r search.Request, ids []string) ([]search.Hit, error) {
	var valid []string
	for _, id := range ids {
		if uuidShape.MatchString(id) {
			valid = append(valid, id)
		}
	}
	q := newQuery(r)
	union := q.arms(r, byID, hitColumns("0"), valid)
	if union == "" || len(valid) == 0 {
		return nil, nil
	}
	hits, err := s.hits(ctx, byID, r, titled(union), q.args)
	if err != nil {
		return nil, err
	}
	// In the order the caller asked for.
	byPosition := map[string]int{}
	for i, id := range valid {
		byPosition[strings.ToLower(id)] = i
	}
	slices.SortFunc(hits, func(a, b search.Hit) int { return byPosition[a.ID] - byPosition[b.ID] })
	return hits, nil
}

func (s *Search) hits(ctx context.Context, how matching, r search.Request, sql string, args []any) ([]search.Hit, error) {
	var hits []search.Hit
	err := s.withTransaction(ctx, how, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, sql, args...)
		var err error
		hits, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (search.Hit, error) {
			var h search.Hit
			err := row.Scan(&h.ID, &h.Collection, &h.Slug, &h.Locale, &h.Title, &h.PublishedAt, &h.Score)
			return h, err
		})
		if err != nil {
			return err
		}
		return s.snippets(ctx, tx, how, r, hits)
	})
	return hits, err
}

// snippets gives each hit the passage that matches best among the fields the caller may read.
func (s *Search) snippets(ctx context.Context, tx pgx.Tx, how matching, r search.Request, hits []search.Hit) error {
	if len(hits) == 0 {
		return nil
	}
	ids := make([]string, len(hits))
	for i, h := range hits {
		ids[i] = h.ID
	}
	// Without a word to find, a passage is the opening of the longest field.
	byMatch := how == byWords
	rows, _ := tx.Query(ctx, `SELECT f.entry_id::text, f.field, f.weight,
			ts_headline(search_config($1), f.text, w.tsquery, $3)
		FROM (SELECT websearch_to_tsquery(search_config($1), $2) AS tsquery) w, search_fields f
		WHERE f.entry_id = ANY($4::uuid[])
			AND CASE WHEN $5 THEN f.vector @@ w.tsquery ELSE f.weight IN ('B', 'D') END`, r.Locale, r.Text, headlineOptions, ids, byMatch)
	type passage struct{ field, weight, text string }
	found := map[string][]passage{}
	var id string
	var p passage
	if _, err := pgx.ForEachRow(rows, []any{&id, &p.field, &p.weight, &p.text}, func() error {
		found[id] = append(found[id], p)
		return nil
	}); err != nil {
		return err
	}
	hidden := map[string][]string{}
	for _, sc := range r.Scopes {
		hidden[sc.Collection] = sc.Hidden
	}
	for i, h := range hits {
		best, bestRank := "", -1
		for _, p := range found[h.ID] {
			if slices.Contains(hidden[h.Collection], p.field) {
				continue
			}
			// A body says more of a match than a title the hit already shows.
			if rank := strings.Index("ADCB", p.weight); rank >= 0 && rank > bestRank {
				best, bestRank = p.text, rank
			}
		}
		hits[i].Snippet = fragments(best)
	}
	return nil
}

// fragments splits a headline at its sentinels into the pieces to print, without markup.
func fragments(headline string) []search.Fragment {
	var out []search.Fragment
	match := false
	rest := headline
	for rest != "" {
		next := matchStart
		if match {
			next = matchStop
		}
		before, after, found := strings.Cut(rest, next)
		if text := cleanText(before); text != "" {
			out = append(out, search.Fragment{Text: text, Match: match})
		}
		if !found {
			break
		}
		rest, match = after, !match
	}
	return out
}

// cleanText collapses the whitespace of a passage and drops any stray sentinel.
func cleanText(s string) string {
	s = strings.NewReplacer(matchStart, "", matchStop, "").Replace(s)
	words := strings.Fields(s)
	if len(words) == 0 {
		return ""
	}
	text := strings.Join(words, " ")
	// Keep the spaces that separate a match from its neighbours.
	if first, _ := utf8.DecodeRuneInString(s); unicode.IsSpace(first) {
		text = " " + text
	}
	if last, _ := utf8.DecodeLastRuneInString(s); unicode.IsSpace(last) {
		text += " "
	}
	return text
}

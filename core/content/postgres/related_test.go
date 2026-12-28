package postgres

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/content"
)

// Spec: F-RECH-03, ADR-0093: ranking by shared terms reads the index of the copy it looks in, not the
// whole collection.
func TestRankingByTermsReadsAnIndex(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	s := content.NewService(repo)
	ctx := t.Context()
	for _, c := range []content.Collection{{Handle: "topics", Name: "Topics", Classification: true}, {Handle: "posts", Name: "Posts", Related: true}} {
		if _, err := s.CreateCollection(ctx, c, json.RawMessage(`{"type": "object"}`)); err != nil {
			t.Fatal(err)
		}
	}
	term, err := s.CreateEntry(ctx, content.Entry{Collection: "topics", Slug: "go", Data: json.RawMessage(`{"title": "Go"}`)})
	if err != nil {
		t.Fatal(err)
	}
	// One post in a hundred holds the term.
	if _, err := db.Exec(ctx, `INSERT INTO entries (collection_id, schema_version, slug, locale, data, author_id,
			published_revision, published_schema_version, published_slug, published_locale, published_data, published_at)
		SELECT d.id, 1, 'p' || n, 'en', data, 'a', 1, 1, 'p' || n, 'en', data, now()
		FROM schema_definitions d, generate_series(1, 10000) n, LATERAL (SELECT jsonb_build_object('title', n,
			'topics', jsonb_build_array(CASE WHEN n % 100 = 0 THEN $1::text ELSE gen_random_uuid()::text END)) AS data) made
		WHERE d.handle = 'posts'`, term.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `ANALYZE entries`); err != nil {
		t.Fatal(err)
	}
	q := content.RelatedQuery{
		Entry: content.Entry{Collection: "posts", Locale: "en"}, Terms: []string{term.ID}, Leave: []string{}, Limit: 6,
		TermFields: []content.ReferenceField{{Collection: "posts", Key: "topics", Multiple: true}},
	}
	for index, sql := range map[string]string{"entries_data_idx": rankWorking, "entries_published_data_idx": rankPublished} {
		q.Published = sql == rankPublished
		if found, err := repo.RankByTerms(ctx, q); err != nil || len(found) != 6 || found[0].SharedTerms != 1 {
			t.Fatalf("RankByTerms(%s) = %+v, %v", index, found, err)
		}
		rows, _ := db.Query(ctx, `EXPLAIN `+sql, q.Terms, []string{"topics"}, []bool{true}, "en", "posts", q.Leave, "", q.Limit)
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if plan := strings.Join(lines, "\n"); err != nil || !strings.Contains(plan, index) {
			t.Errorf("the plan does not read %s: %v\n%s", index, err, plan)
		}
	}
}

func TestTranslationGroupsOfEntriesThatWereNeverTranslated(t *testing.T) {
	repo := NewRepository(testDB(t))
	createCollectionA(t, repo)
	e := newEntry(t, repo, "a", "one")
	groups, err := repo.TranslationGroups(t.Context(), []string{e.ID, "00000000-0000-0000-0000-000000000000"})
	if err != nil || len(groups) != 1 || groups[e.ID] != e.ID {
		t.Errorf("TranslationGroups() = %v, %v; want the entry's own ID", groups, err)
	}
	if groups, err := repo.TranslationGroups(t.Context(), nil); err != nil || len(groups) != 0 {
		t.Errorf("TranslationGroups(nil) = %v, %v", groups, err)
	}
}

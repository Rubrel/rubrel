package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/content"
)

// Spec: F-RECH-03, ADR-0093: related entries, ranked by the terms they share.

// TranslationGroups implements content.Repository.
func (r *Repository) TranslationGroups(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, _ := r.db.Query(ctx, `SELECT id::text, coalesce(translation_group, id)::text
		FROM entries WHERE deleted_at IS NULL AND id = ANY($1::uuid[])`, ids)
	var id, group string
	_, err := pgx.ForEachRow(rows, []any{&id, &group}, func() error {
		out[id] = group
		return nil
	})
	return out, translate(err)
}

// The ranking looks for the documents an entry's data contains when it holds one of the terms, in any of
// their languages: containment reads the GIN index of the copy. concept is the translation group of a
// term, so that a term counts once whatever its language and the field it is in.
const (
	rankByTerms = `WITH term AS MATERIALIZED (
			SELECT DISTINCT coalesce(t.translation_group, t.id) AS concept, named.id
			FROM entries t
			JOIN schema_definitions d ON d.id = t.collection_id AND (d.settings->>'classification')::boolean
			JOIN entries named ON named.deleted_at IS NULL
				AND (named.id = t.id OR named.translation_group = t.translation_group)
			WHERE t.id = ANY($1::uuid[]) AND t.deleted_at IS NULL
		), held AS MATERIALIZED (
			SELECT term.concept, jsonb_build_object(f.key,
				CASE WHEN f.multiple THEN jsonb_build_array(term.id::text) ELSE to_jsonb(term.id::text) END) AS document
			FROM term CROSS JOIN unnest($2::text[], $3::boolean[]) AS f (key, multiple)
		)
		SELECT e.id::text, (SELECT count(DISTINCT held.concept) FROM held WHERE e.data @> held.document) AS shared
		FROM `
	rankedWhere = `
		WHERE e.deleted_at IS NULL AND e.locale = $4 AND e.data @> ANY (ARRAY(SELECT document FROM held))
			AND e.collection_id = (SELECT x.id FROM schema_definitions x WHERE x.kind = 'collection' AND x.handle = $5)
			AND coalesce(e.translation_group, e.id) <> ALL ($6::uuid[]) AND ($7 = '' OR e.author_id = $7)
		ORDER BY shared DESC, e.updated_at DESC, e.id LIMIT $8`
	rankWorking   = rankByTerms + `entries e` + rankedWhere
	rankPublished = rankByTerms + `(SELECT id, collection_id, published_data AS data, published_locale AS locale,
				published_at AS updated_at, author_id, translation_group, deleted_at
			FROM entries
			WHERE published_revision IS NOT NULL AND (unpublish_at IS NULL OR unpublish_at > now())) e` + rankedWhere
)

// RankByTerms implements content.Repository.
func (r *Repository) RankByTerms(ctx context.Context, q content.RelatedQuery) ([]content.RelatedMatch, error) {
	keys, multiple := make([]string, len(q.TermFields)), make([]bool, len(q.TermFields))
	for i, f := range q.TermFields {
		keys[i], multiple[i] = f.Key, f.Multiple
	}
	sql := rankWorking
	if q.Published {
		sql = rankPublished
	}
	rows, _ := r.db.Query(ctx, sql, q.Terms, keys, multiple, q.Entry.Locale, q.Entry.Collection, q.Leave, q.AuthorID, q.Limit)
	matches, err := pgx.CollectRows(rows, pgx.RowToStructByPos[content.RelatedMatch])
	return matches, translate(err)
}

package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/content"
)

// EntryCollections implements content.Repository. An ID that is not a UUID names no entry.
func (r *Repository) EntryCollections(ctx context.Context, ids []string) (map[string]content.Referrer, error) {
	rows, _ := r.db.Query(ctx, `SELECT e.id::text, d.handle, e.author_id
		FROM entries e JOIN schema_definitions d ON d.id = e.collection_id
		WHERE e.deleted_at IS NULL AND e.id::text = ANY($1)`, ids)
	out := map[string]content.Referrer{}
	var found content.Referrer
	_, err := pgx.ForEachRow(rows, []any{&found.ID, &found.Collection, &found.AuthorID}, func() error {
		out[found.ID] = found
		return nil
	})
	return out, translate(err)
}

// Referrers implements content.Repository. Containment uses the GIN indexes on both copies.
func (r *Repository) Referrers(ctx context.Context, within []content.Containment, id string, limit int) ([]content.Referrer, int, error) {
	collections := make([]string, len(within))
	documents := make([]string, len(within))
	for i, c := range within {
		collections[i], documents[i] = c.Collection, string(c.Document)
	}
	rows, _ := r.db.Query(ctx, `SELECT handle, id, slug, title, author_id, count(*) OVER ()
		FROM (SELECT DISTINCT d.handle, e.id::text AS id, e.slug, coalesce(e.data->>'title', '') AS title,
				e.author_id, e.updated_at
			FROM unnest($1::text[], $2::text[]) AS w (handle, document)
			JOIN schema_definitions d ON d.kind = 'collection' AND d.handle = w.handle
			JOIN entries e ON e.collection_id = d.id AND e.deleted_at IS NULL
				AND (e.data @> w.document::jsonb OR e.published_data @> w.document::jsonb)
			WHERE e.id::text <> $3) found
		ORDER BY updated_at DESC, id LIMIT $4`, collections, documents, id, limit)
	var out []content.Referrer
	var found content.Referrer
	total := 0
	_, err := pgx.ForEachRow(rows, []any{&found.Collection, &found.ID, &found.Slug, &found.Title, &found.AuthorID, &total}, func() error {
		out = append(out, found)
		return nil
	})
	return out, total, translate(err)
}

package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
)

// PlaceEntries implements content.Repository.
func (r *Repository) PlaceEntries(ctx context.Context, collection string, ids []string, ev audit.Event) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE entries e SET sort_position = placed.position
			FROM unnest($2::uuid[]) WITH ORDINALITY AS placed (id, position)
			WHERE e.id = placed.id AND e.deleted_at IS NULL
				AND e.collection_id = (SELECT x.id FROM schema_definitions x WHERE x.kind = 'collection' AND x.handle = $1)`,
			collection, ids)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != int64(len(ids)) {
			return content.ErrNotFound
		}
		return record(ctx, tx, ev)
	})
}

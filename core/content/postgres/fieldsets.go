package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
)

// FieldSets implements content.Repository.
func (r *Repository) FieldSets(ctx context.Context) ([]content.StoredFieldSet, error) {
	rows, _ := r.db.Query(ctx, `SELECT d.handle, d.name, d.current_version, s.schema
		FROM schema_definitions d JOIN schema_revisions s ON s.definition_id = d.id AND s.version = d.current_version
		WHERE d.kind = 'fieldset' ORDER BY d.handle`)
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[content.StoredFieldSet])
	return all, translate(err)
}

// CreateFieldSet implements content.Repository.
func (r *Repository) CreateFieldSet(ctx context.Context, set content.StoredFieldSet, event audit.Event) error {
	return translate(r.inTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `WITH created AS (
				INSERT INTO schema_definitions (kind, handle, name, current_version)
				VALUES ('fieldset', $1, $2, 1) RETURNING id)
			INSERT INTO schema_revisions (definition_id, version, schema, author_kind, author_id)
			SELECT id, 1, $3, $4, $5 FROM created`, set.Handle, set.Name, set.Schema, event.Actor.Kind, event.Actor.ID)
		if err != nil {
			return err
		}
		return record(ctx, tx, event)
	}))
}

// DeleteFieldSet implements content.Repository.
func (r *Repository) DeleteFieldSet(ctx context.Context, handle string, event audit.Event) error {
	return r.removeAudited(ctx, event, `DELETE FROM schema_definitions WHERE kind = 'fieldset' AND handle = $1`, handle)
}

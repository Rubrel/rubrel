package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
)

const revisionColumns = `number, schema_version, slug, locale, data, reason, coalesce(based_on, 0),
	author_kind, author_id, created_at`

const selectEntryRevisions = `SELECT ` + revisionColumns + ` FROM entry_revisions WHERE entry_id = $1`

const (
	selectEntryRevision = selectEntryRevisions + ` AND number = $2`
	selectAutosave      = selectEntryRevisions + ` AND author_kind = $2 AND author_id = $3 AND reason = 'autosave'`
	selectRevisionPage  = selectEntryRevisions + ` AND ($2 = 0 OR number < $2) ORDER BY number DESC LIMIT $3`
)

func scanRevision(row pgx.CollectableRow) (content.Revision, error) {
	var r content.Revision
	err := row.Scan(&r.Number, &r.SchemaVersion, &r.Slug, &r.Locale, &r.Data, &r.Reason, &r.BasedOn,
		&r.Author.Kind, &r.Author.ID, &r.CreatedAt)
	return r, err
}

// SaveAutosave implements content.Repository.
func (r *Repository) SaveAutosave(ctx context.Context, id string, rev content.Revision, ev audit.Event) (content.Revision, error) {
	var out content.Revision
	if rev.BasedOn != clampInt4(rev.BasedOn) {
		return out, fmt.Errorf("%w: no revision %d exists to base an autosave on", content.ErrInvalid, rev.BasedOn)
	}
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		// Locking the entry orders its revision numbers with those of concurrent saves.
		if _, err := readEntry(ctx, tx, lockEntry, id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE entry_revisions SET schema_version = $4, slug = $5, locale = $6,
				data = $7, based_on = $8, created_at = now()
			WHERE entry_id = $1 AND author_kind = $2 AND author_id = $3 AND reason = 'autosave'`,
			id, rev.Author.Kind, rev.Author.ID, rev.SchemaVersion, rev.Slug, rev.Locale, rev.Data, rev.BasedOn)
		if err == nil && tag.RowsAffected() == 0 {
			err = insertAutosave(ctx, tx, id, rev, ev)
		}
		if err != nil {
			return err
		}
		rows, _ := tx.Query(ctx, selectAutosave, id, rev.Author.Kind, rev.Author.ID)
		out, err = pgx.CollectExactlyOneRow(rows, scanRevision)
		return err
	})
	return out, err
}

func insertAutosave(ctx context.Context, tx pgx.Tx, id string, rev content.Revision, ev audit.Event) error {
	_, err := tx.Exec(ctx, `INSERT INTO entry_revisions
			(entry_id, number, schema_version, slug, locale, data, reason, based_on, author_kind, author_id)
		SELECT $1, max(number) + 1, $2, $3, $4, $5, 'autosave', $6, $7, $8 FROM entry_revisions WHERE entry_id = $1`,
		id, rev.SchemaVersion, rev.Slug, rev.Locale, rev.Data, rev.BasedOn, rev.Author.Kind, rev.Author.ID)
	if err != nil {
		return err
	}
	return record(ctx, tx, ev)
}

// Revisions implements content.Repository.
func (r *Repository) Revisions(ctx context.Context, id string, before, limit int) ([]content.Revision, error) {
	rows, _ := r.db.Query(ctx, selectRevisionPage, id, clampInt4(before), limit)
	all, err := pgx.CollectRows(rows, scanRevision)
	return all, translate(err)
}

// Revision implements content.Repository.
func (r *Repository) Revision(ctx context.Context, id string, number int) (content.Revision, error) {
	rows, _ := r.db.Query(ctx, selectEntryRevision, id, clampInt4(number))
	rev, err := pgx.CollectExactlyOneRow(rows, scanRevision)
	return rev, translate(err)
}

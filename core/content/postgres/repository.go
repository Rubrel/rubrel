// Package postgres stores content in PostgreSQL: definitions and their schema revisions in their own
// tables, entries as JSONB in one generic table (ADR 0002, 0003). It is the only package that talks to
// the database driver; everything else uses content.Repository.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/content"
)

// Repository implements content.Repository on a PostgreSQL connection pool.
type Repository struct {
	db *pgxpool.Pool
}

var _ content.Repository = (*Repository)(nil)

// NewRepository returns a repository using db. Run database.Migrate first.
func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

// collectionSettings is the JSONB "settings" column of a collection definition.
type collectionSettings struct {
	URLPattern string           `json:"url_pattern,omitempty"`
	Icon       string           `json:"icon,omitempty"`
	Sort       content.SortMode `json:"sort"`
}

const selectCollections = `SELECT handle, name, settings, current_version, created_at, updated_at
	FROM schema_definitions WHERE kind = 'collection'`

const (
	selectCollection     = selectCollections + ` AND handle = $1`
	selectAllCollections = selectCollections + ` ORDER BY handle`
)

// CreateCollection implements content.Repository.
func (r *Repository) CreateCollection(ctx context.Context, c content.Collection, schema json.RawMessage) (content.Collection, error) {
	settings := collectionSettings{URLPattern: c.URLPattern, Icon: c.Icon, Sort: c.Sort}
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO schema_definitions (kind, handle, name, settings, current_version)
			VALUES ('collection', $1, $2, $3, 1) RETURNING id, current_version, created_at, updated_at`,
			c.Handle, c.Name, settings).Scan(&id, &c.SchemaVersion, &c.CreatedAt, &c.UpdatedAt)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO schema_revisions (definition_id, version, schema) VALUES ($1, 1, $2)`, id, schema)
		return err
	})
	return c, translate(err)
}

// Collection implements content.Repository.
func (r *Repository) Collection(ctx context.Context, handle string) (content.Collection, error) {
	rows, _ := r.db.Query(ctx, selectCollection, handle)
	c, err := pgx.CollectExactlyOneRow(rows, scanCollection)
	return c, translate(err)
}

// Collections implements content.Repository.
func (r *Repository) Collections(ctx context.Context) ([]content.Collection, error) {
	rows, _ := r.db.Query(ctx, selectAllCollections)
	all, err := pgx.CollectRows(rows, scanCollection)
	return all, translate(err)
}

// UpdateCollection implements content.Repository.
func (r *Repository) UpdateCollection(ctx context.Context, c content.Collection) (content.Collection, error) {
	settings := collectionSettings{URLPattern: c.URLPattern, Icon: c.Icon, Sort: c.Sort}
	rows, _ := r.db.Query(ctx, `UPDATE schema_definitions SET name = $2, settings = $3, updated_at = now()
		WHERE kind = 'collection' AND handle = $1
		RETURNING handle, name, settings, current_version, created_at, updated_at`, c.Handle, c.Name, settings)
	updated, err := pgx.CollectExactlyOneRow(rows, scanCollection)
	return updated, translate(err)
}

// DeleteCollection implements content.Repository. Entries in the trash go with the collection: their
// schema history is deleted, so they could never be restored.
func (r *Repository) DeleteCollection(ctx context.Context, handle string) error {
	return translate(pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var id int64
		var live bool
		err := tx.QueryRow(ctx, `SELECT d.id, EXISTS (SELECT 1 FROM entries e WHERE e.collection_id = d.id AND e.deleted_at IS NULL)
			FROM schema_definitions d WHERE d.kind = 'collection' AND d.handle = $1 FOR UPDATE`, handle).Scan(&id, &live)
		if err != nil {
			return err
		}
		if live {
			return fmt.Errorf("%w: the collection still has entries", content.ErrConflict)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM entries WHERE collection_id = $1`, id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM schema_definitions WHERE id = $1`, id)
		return err
	}))
}

func scanCollection(row pgx.CollectableRow) (content.Collection, error) {
	var c content.Collection
	var s collectionSettings
	err := row.Scan(&c.Handle, &c.Name, &s, &c.SchemaVersion, &c.CreatedAt, &c.UpdatedAt)
	c.URLPattern, c.Icon, c.Sort = s.URLPattern, s.Icon, s.Sort
	return c, err
}

// AddSchemaRevision implements content.Repository. Bumping the version and inserting the revision is
// one statement, conditioned on basedOn, so two concurrent edits cannot both succeed.
func (r *Repository) AddSchemaRevision(ctx context.Context, collection string, basedOn int, schema json.RawMessage) (content.SchemaRevision, error) {
	rev := content.SchemaRevision{Collection: collection, Schema: schema}
	err := r.db.QueryRow(ctx, `WITH bumped AS (
			UPDATE schema_definitions SET current_version = current_version + 1, updated_at = now()
			WHERE kind = 'collection' AND handle = $1 AND current_version = $2
			RETURNING id, current_version)
		INSERT INTO schema_revisions (definition_id, version, schema)
		SELECT id, current_version, $3 FROM bumped
		RETURNING version, created_at`, collection, basedOn, schema).Scan(&rev.Version, &rev.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return rev, r.staleOrMissing(ctx, collection)
	}
	return rev, translate(err)
}

// staleOrMissing explains why a write conditioned on the current schema version matched no row.
func (r *Repository) staleOrMissing(ctx context.Context, collection string) error {
	if _, err := r.Collection(ctx, collection); err != nil {
		return err
	}
	return content.ErrConflict
}

const selectRevisions = `SELECT d.handle, r.version, r.schema, r.created_at
	FROM schema_revisions r JOIN schema_definitions d ON d.id = r.definition_id
	WHERE d.kind = 'collection' AND d.handle = $1`

const (
	selectRevision     = selectRevisions + ` AND r.version = $2`
	selectAllRevisions = selectRevisions + ` ORDER BY r.version`
)

// SchemaRevision implements content.Repository.
func (r *Repository) SchemaRevision(ctx context.Context, collection string, version int) (content.SchemaRevision, error) {
	rows, _ := r.db.Query(ctx, selectRevision, collection, version)
	rev, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[content.SchemaRevision])
	return rev, translate(err)
}

// SchemaRevisions implements content.Repository.
func (r *Repository) SchemaRevisions(ctx context.Context, collection string) ([]content.SchemaRevision, error) {
	rows, _ := r.db.Query(ctx, selectAllRevisions, collection)
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[content.SchemaRevision])
	if err == nil && len(all) == 0 {
		return nil, content.ErrNotFound // every collection has at least version 1
	}
	return all, translate(err)
}

// CreateEntry implements content.Repository.
func (r *Repository) CreateEntry(ctx context.Context, e content.Entry) (content.Entry, error) {
	err := r.db.QueryRow(ctx, `INSERT INTO entries (collection_id, schema_version, slug, locale, data)
		SELECT id, current_version, $3, $4, $5 FROM schema_definitions
		WHERE kind = 'collection' AND handle = $1 AND current_version = $2
		RETURNING id::text, status, created_at, updated_at`,
		e.Collection, e.SchemaVersion, e.Slug, e.Locale, e.Data).Scan(&e.ID, &e.Status, &e.CreatedAt, &e.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, r.staleOrMissing(ctx, e.Collection)
	}
	return e, translate(err)
}

// UpdateEntry implements content.Repository.
func (r *Repository) UpdateEntry(ctx context.Context, e content.Entry) (content.Entry, error) {
	err := r.db.QueryRow(ctx, `UPDATE entries e
		SET slug = $3, locale = $4, data = $5, schema_version = d.current_version, updated_at = now()
		FROM schema_definitions d
		WHERE e.id = $1 AND e.deleted_at IS NULL AND d.id = e.collection_id AND d.current_version = $2
		RETURNING d.handle, e.status, e.created_at, e.updated_at`,
		e.ID, e.SchemaVersion, e.Slug, e.Locale, e.Data).Scan(&e.Collection, &e.Status, &e.CreatedAt, &e.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err := r.Entry(ctx, e.ID); err != nil {
			return e, err
		}
		return e, content.ErrConflict
	}
	return e, translate(err)
}

const selectEntries = `SELECT e.id::text, d.handle, e.schema_version, e.slug, e.locale, e.status, e.data,
		e.created_at, e.updated_at
	FROM entries e JOIN schema_definitions d ON d.id = e.collection_id
	WHERE e.deleted_at IS NULL`

const selectEntry = selectEntries + ` AND e.id = $1`

// Entry implements content.Repository.
func (r *Repository) Entry(ctx context.Context, id string) (content.Entry, error) {
	rows, _ := r.db.Query(ctx, selectEntry, id)
	e, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[content.Entry])
	return e, translate(err)
}

// FindEntries implements content.Repository.
func (r *Repository) FindEntries(ctx context.Context, q content.EntryQuery) ([]content.Entry, error) {
	sql, args := findEntries(q)
	rows, _ := r.db.Query(ctx, sql, args...)
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[content.Entry])
	return all, translate(err)
}

// DeleteEntry implements content.Repository.
func (r *Repository) DeleteEntry(ctx context.Context, id string) error {
	tag, err := r.db.Exec(ctx, `UPDATE entries SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return content.ErrNotFound
	}
	return translate(err)
}

// translate maps driver errors to the content package's errors.
func translate(err error) error {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return content.ErrNotFound
	case errors.As(err, &pgErr) && pgErr.Code == "23505": // unique_violation: handle or slug taken
		return content.ErrConflict
	case errors.As(err, &pgErr) && pgErr.Code == "23503": // foreign_key_violation: an entry was written meanwhile
		return content.ErrConflict
	case errors.As(err, &pgErr) && pgErr.Code == "22P02": // invalid_text_representation: not a UUID
		return content.ErrNotFound
	}
	return err
}

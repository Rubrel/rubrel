// Package postgres stores content in PostgreSQL: definitions and their schema revisions in their own
// tables, entries as JSONB in one generic table (ADR 0002, 0003). It is the only package that talks to
// the database driver; everything else uses content.Repository.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/audit"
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
	// Classification marks a collection of terms (F-CONT-06).
	Classification bool `json:"classification,omitempty"`
	// Kind is "global" or "menu" for those (F-CONT-07).
	Kind content.Kind `json:"kind,omitempty"`
	// Related turns on related entries (F-RECH-03).
	Related bool `json:"related,omitempty"`
}

func settingsOf(c content.Collection) collectionSettings {
	return collectionSettings{URLPattern: c.URLPattern, Icon: c.Icon, Sort: c.Sort, Classification: c.Classification, Kind: c.Kind, Related: c.Related}
}

const selectCollections = `SELECT handle, name, settings, current_version, created_at, updated_at
	FROM schema_definitions WHERE kind = 'collection'`

const (
	selectCollection     = selectCollections + ` AND handle = $1`
	selectAllCollections = selectCollections + ` ORDER BY handle`
)

// CreateCollection implements content.Repository.
func (r *Repository) CreateCollection(ctx context.Context, c content.Collection, schema json.RawMessage, grants []content.RoleGrant, ev audit.Event) (content.Collection, error) {
	settings := settingsOf(c)
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO schema_definitions (kind, handle, name, settings, current_version)
			VALUES ('collection', $1, $2, $3, 1) RETURNING id, current_version, created_at, updated_at`,
			c.Handle, c.Name, settings).Scan(&id, &c.SchemaVersion, &c.CreatedAt, &c.UpdatedAt)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO schema_revisions (definition_id, version, schema) VALUES ($1, 1, $2)`, id, schema); err != nil {
			return err
		}
		if err := give(ctx, tx, grants); err != nil {
			return err
		}
		return record(ctx, tx, ev)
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
func (r *Repository) UpdateCollection(ctx context.Context, c content.Collection, ev audit.Event) (content.Collection, error) {
	settings := settingsOf(c)
	var updated content.Collection
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `UPDATE schema_definitions SET name = $2, settings = $3, updated_at = now()
			WHERE kind = 'collection' AND handle = $1
			RETURNING handle, name, settings, current_version, created_at, updated_at`, c.Handle, c.Name, settings)
		var err error
		if updated, err = pgx.CollectExactlyOneRow(rows, scanCollection); err != nil {
			return err
		}
		return record(ctx, tx, ev)
	})
	return updated, translate(err)
}

// DeleteCollection implements content.Repository. Entries in the trash go with the collection: their
// schema history is deleted, so they could never be restored.
func (r *Repository) DeleteCollection(ctx context.Context, handle string, ev audit.Event) error {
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
		if _, err = tx.Exec(ctx, `DELETE FROM schema_definitions WHERE id = $1`, id); err != nil {
			return err
		}
		if err := takeBack(ctx, tx, handle); err != nil {
			return err
		}
		return record(ctx, tx, ev)
	}))
}

func scanCollection(row pgx.CollectableRow) (content.Collection, error) {
	var c content.Collection
	var s collectionSettings
	err := row.Scan(&c.Handle, &c.Name, &s, &c.SchemaVersion, &c.CreatedAt, &c.UpdatedAt)
	c.URLPattern, c.Icon, c.Sort, c.Classification, c.Kind, c.Related = s.URLPattern, s.Icon, s.Sort, s.Classification, s.Kind, s.Related
	return c, err
}

// staleOrMissing explains why a write conditioned on the current schema version matched no row.
func (r *Repository) staleOrMissing(ctx context.Context, collection string) error {
	if _, err := r.Collection(ctx, collection); err != nil {
		return err
	}
	return content.ErrConflict
}

const selectRevisions = `SELECT d.handle, r.version, r.schema, r.created_at, r.author_kind, r.author_id
	FROM schema_revisions r JOIN schema_definitions d ON d.id = r.definition_id
	WHERE d.kind = 'collection' AND d.handle = $1`

const (
	selectRevision     = selectRevisions + ` AND r.version = $2`
	selectAllRevisions = selectRevisions + ` ORDER BY r.version`
)

// SchemaRevision implements content.Repository.
func (r *Repository) SchemaRevision(ctx context.Context, collection string, version int) (content.SchemaRevision, error) {
	version = clampInt4(version)
	rows, _ := r.db.Query(ctx, selectRevision, collection, version)
	rev, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[content.SchemaRevision])
	return rev, translate(err)
}

// clampInt4 brings a number from the API into the range of the int4 columns that revision and version
// numbers are stored in. A number outside it names nothing that exists, and the clamped one is no more
// likely to: it never reaches the driver as a value it cannot encode (a 500 in the API contract gate).
func clampInt4(n int) int {
	return min(max(n, math.MinInt32), math.MaxInt32)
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
	case errors.As(err, &pgErr) && (pgErr.Code == "22P05" || pgErr.Code == "22021"): // a NUL or half a surrogate pair
		return fmt.Errorf("%w: the text holds a character that cannot be stored", content.ErrInvalid)
	case errors.As(err, &pgErr) && pgErr.Code == "22P02": // invalid_text_representation: not a UUID
		return content.ErrNotFound
	}
	return err
}

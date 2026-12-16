package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/media"
)

// Near-duplicates are compared one by one: the number of differing bits has no index. It is read for one
// file at a time.
const similar = `SELECT ` + columns + ` FROM assets
	WHERE id <> $1 AND sha256 <> $2 AND perceptual_hash IS NOT NULL
		AND bit_count((perceptual_hash # $3)::bit(64)) <= $4
	ORDER BY bit_count((perceptual_hash # $3)::bit(64)), created_at, id LIMIT $5`

// Similar implements media.Repository.
func (r *Repository) Similar(ctx context.Context, a media.Asset, distance, limit int) ([]media.Asset, error) {
	rows, err := r.db.Query(ctx, similar, a.ID, a.SHA256, signed(a.PerceptualHash), distance, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scan)
}

// Rows another instance is marking are skipped rather than waited for: it alerts them.
const claimExpiring = `UPDATE assets SET alerted_for = expires_on WHERE id IN (
		SELECT id FROM assets WHERE expires_on < $1::date AND alerted_for IS DISTINCT FROM expires_on
		ORDER BY expires_on, id LIMIT $2 FOR UPDATE SKIP LOCKED)
	RETURNING id::text`

// ClaimExpiring implements media.Repository.
func (r *Repository) ClaimExpiring(ctx context.Context, day time.Time, limit int, e audit.Event) ([]string, error) {
	var claimed []string
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, claimExpiring, day, limit)
		if err != nil {
			return err
		}
		if claimed, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
		for _, id := range claimed {
			line := e
			line.Target += id
			if err := record(ctx, tx, line); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}

// unstorable turns PostgreSQL's refusal of a text it cannot hold (a NUL character, half a surrogate pair) into
// the caller's mistake it is.
func unstorable(err error) error {
	var refused *pgconn.PgError
	if errors.As(err, &refused) && (refused.Code == "22021" || refused.Code == "22P05" || refused.Code == "22P02") {
		return fmt.Errorf("%w: the text holds a character that cannot be stored", media.ErrInvalid)
	}
	return err
}

const libraryColumns = `handle, name, fields, schema, created_at, updated_at`

const (
	selectLibraries = `SELECT ` + libraryColumns + ` FROM media_libraries ORDER BY name, handle`
	selectLibrary   = `SELECT ` + libraryColumns + ` FROM media_libraries WHERE handle = $1`
	deleteLibrary   = `DELETE FROM media_libraries WHERE handle = $1 RETURNING ` + libraryColumns
)

func scanLibrary(row pgx.CollectableRow) (media.Library, error) {
	var l media.Library
	var schema []byte
	err := row.Scan(&l.Handle, &l.Name, &l.Fields, &schema, &l.CreatedAt, &l.UpdatedAt)
	l.Schema = schema
	if len(l.Fields) == 0 {
		l.Fields = nil
	}
	return l, err
}

// Libraries implements media.Repository.
func (r *Repository) Libraries(ctx context.Context) ([]media.Library, error) {
	rows, err := r.db.Query(ctx, selectLibraries)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanLibrary)
}

// Library implements media.Repository.
func (r *Repository) Library(ctx context.Context, handle string) (media.Library, error) {
	rows, err := r.db.Query(ctx, selectLibrary, handle)
	if err != nil {
		return media.Library{}, err
	}
	l, err := pgx.CollectExactlyOneRow(rows, scanLibrary)
	if errors.Is(err, pgx.ErrNoRows) {
		return media.Library{}, media.ErrNotFound
	}
	return l, unstorable(err)
}

// writeLibrary runs a statement that returns the written library, with its audit line.
func (r *Repository) writeLibrary(ctx context.Context, e audit.Event, query string, args ...any) (media.Library, error) {
	var written media.Library
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		if written, err = pgx.CollectExactlyOneRow(rows, scanLibrary); err != nil {
			return err
		}
		return record(ctx, tx, e)
	})
	var refused *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return media.Library{}, media.ErrNotFound
	case errors.As(err, &refused) && refused.Code == "23505":
		return media.Library{}, media.ErrTaken
	case err != nil:
		return media.Library{}, unstorable(err)
	}
	return written, nil
}

// blueprint is a library's fields and schema as their columns take them.
func blueprint(l media.Library) (fields, schema any) {
	fields = json.RawMessage(`[]`)
	if len(l.Fields) > 0 {
		fields = l.Fields
	}
	if len(l.Schema) > 0 {
		schema = l.Schema
	}
	return fields, schema
}

const (
	insertLibrary = `INSERT INTO media_libraries (handle, name, fields, schema) VALUES ($1, $2, $3, $4)
		RETURNING ` + libraryColumns
	updateLibrary = `UPDATE media_libraries SET name = $2, fields = $3, schema = $4, updated_at = now()
		WHERE handle = $1 RETURNING ` + libraryColumns
)

// saveLibrary runs insertLibrary or updateLibrary, which take the same values.
func (r *Repository) saveLibrary(ctx context.Context, e audit.Event, query string, l media.Library) (media.Library, error) {
	fields, schema := blueprint(l)
	return r.writeLibrary(ctx, e, query, l.Handle, l.Name, fields, schema)
}

// CreateLibrary implements media.Repository.
func (r *Repository) CreateLibrary(ctx context.Context, l media.Library, e audit.Event) (media.Library, error) {
	return r.saveLibrary(ctx, e, insertLibrary, l)
}

// UpdateLibrary implements media.Repository.
func (r *Repository) UpdateLibrary(ctx context.Context, l media.Library, e audit.Event) (media.Library, error) {
	return r.saveLibrary(ctx, e, updateLibrary, l)
}

// DeleteLibrary implements media.Repository.
func (r *Repository) DeleteLibrary(ctx context.Context, handle string, e audit.Event) error {
	_, err := r.writeLibrary(ctx, e, deleteLibrary, handle)
	var refused *pgconn.PgError
	if errors.As(err, &refused) && refused.Code == "23503" {
		return media.ErrKept
	}
	return err
}

const searchColumns = `id::text, name, filter, created_by, created_at`

const (
	selectSearches = `SELECT ` + searchColumns + ` FROM media_searches ORDER BY name, created_at LIMIT $1`
	insertSearch   = `INSERT INTO media_searches (name, filter, created_by) VALUES ($1, $2, $3)
		RETURNING ` + searchColumns
)

func scanSearch(row pgx.CollectableRow) (media.SavedSearch, error) {
	var s media.SavedSearch
	err := row.Scan(&s.ID, &s.Name, &s.Filter, &s.CreatedBy, &s.CreatedAt)
	return s, err
}

// SavedSearches implements media.Repository.
func (r *Repository) SavedSearches(ctx context.Context) ([]media.SavedSearch, error) {
	rows, err := r.db.Query(ctx, selectSearches, media.MaxSavedSearches)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanSearch)
}

// CreateSavedSearch implements media.Repository.
func (r *Repository) CreateSavedSearch(ctx context.Context, s media.SavedSearch, e audit.Event) (media.SavedSearch, error) {
	var written media.SavedSearch
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, insertSearch, s.Name, s.Filter, s.CreatedBy)
		if err != nil {
			return err
		}
		if written, err = pgx.CollectExactlyOneRow(rows, scanSearch); err != nil {
			return err
		}
		e.Target += written.ID
		return record(ctx, tx, e)
	})
	if err != nil {
		return media.SavedSearch{}, unstorable(err)
	}
	return written, nil
}

// DeleteSavedSearch implements media.Repository.
func (r *Repository) DeleteSavedSearch(ctx context.Context, id string, e audit.Event) error {
	if !idPattern.MatchString(id) {
		return media.ErrNotFound
	}
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		done, err := tx.Exec(ctx, `DELETE FROM media_searches WHERE id = $1`, id)
		if err != nil {
			return err
		}
		if done.RowsAffected() == 0 {
			return media.ErrNotFound
		}
		return record(ctx, tx, e)
	})
}

// Package postgres keeps the media library's records in PostgreSQL (migrations 0006 and 0022). Every write appends its audit line in the same transaction.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/media"
)

// Repository is the PostgreSQL media.Repository.
type Repository struct{ db *pgxpool.Pool }

var _ media.Repository = (*Repository)(nil)

// NewRepository returns a repository on a migrated database.
func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

// The other files with the same bytes come last. OFFSET 0 makes PostgreSQL look them up by sha256, then sort them:
// without it, and before the first ANALYZE that follows a large import, it reads the whole library in date order
// for each row instead, hoping to meet ten duplicates soon.
const columns = `id::text, library, filename, mime_type, size, sha256, storage_key, width, height, focal_x, focal_y,
	crops, alt, credit, license, expires_on, data, provenance, uploaded_by, created_at, updated_at,
	ARRAY(SELECT same.id::text FROM (SELECT other.id, other.created_at FROM assets other
		WHERE other.sha256 = assets.sha256 AND other.id <> assets.id OFFSET 0) same
		ORDER BY same.created_at, same.id LIMIT 10), perceptual_hash`

// idPattern keeps anything that is not a UUID away from the database: it names no asset.
var idPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func scan(row pgx.CollectableRow) (media.Asset, error) {
	var a media.Asset
	// The 64 bits of a hash are kept in a signed column.
	var hash *int64
	err := row.Scan(&a.ID, &a.Library, &a.Filename, &a.MIMEType, &a.Size, &a.SHA256, &a.StorageKey, &a.Width, &a.Height,
		&a.FocalPoint.X, &a.FocalPoint.Y, &a.Crops, &a.Alt, &a.Credit, &a.License, &a.ExpiresOn, &a.Data, &a.Provenance,
		&a.UploadedBy, &a.CreatedAt, &a.UpdatedAt, &a.Duplicates, &hash)
	if hash != nil {
		bits := uint64(*hash) //nolint:gosec // the same 64 bits
		a.PerceptualHash = &bits
	}
	return a, err
}

func one(rows pgx.Rows, err error) (media.Asset, error) {
	if err != nil {
		return media.Asset{}, err
	}
	a, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return media.Asset{}, media.ErrNotFound
	}
	return a, err
}

const insertEvent = `INSERT INTO audit_log (actor_kind, actor_id, action, target, request_id, detail)
	VALUES ($1, $2, $3, $4, $5, COALESCE($6::jsonb, '{}'))`

func record(ctx context.Context, tx pgx.Tx, e audit.Event) error {
	_, err := tx.Exec(ctx, insertEvent, e.Actor.Kind, e.Actor.ID, e.Action, e.Target, e.RequestID, e.Detail)
	return err
}

// write runs a statement that returns the written asset, then records its audit line.
func (r *Repository) write(ctx context.Context, e audit.Event, target func(media.Asset) string, query string, args ...any) (media.Asset, error) {
	var written media.Asset
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var err error
		if written, err = one(tx.Query(ctx, query, args...)); err != nil {
			return err
		}
		e.Target = target(written)
		return record(ctx, tx, e)
	})
	if err != nil {
		return media.Asset{}, err
	}
	return written, nil
}

func signed(hash *uint64) *int64 {
	if hash == nil {
		return nil
	}
	bits := int64(*hash) //nolint:gosec // the same 64 bits
	return &bits
}

// Create implements media.Repository.
func (r *Repository) Create(ctx context.Context, a media.Asset, e audit.Event) (media.Asset, error) {
	prefix := e.Target
	return r.write(ctx, e, func(created media.Asset) string { return prefix + created.ID }, `
		INSERT INTO assets (library, filename, mime_type, size, sha256, storage_key, width, height, focal_x, focal_y,
			alt, uploaded_by, perceptual_hash)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13) RETURNING `+columns,
		a.Library, a.Filename, a.MIMEType, a.Size, a.SHA256, a.StorageKey, a.Width, a.Height, a.FocalPoint.X, a.FocalPoint.Y,
		a.Alt, a.UploadedBy, signed(a.PerceptualHash))
}

const selectAsset = `SELECT ` + columns + ` FROM assets WHERE id = $1`

// Asset implements media.Repository.
func (r *Repository) Asset(ctx context.Context, id string) (media.Asset, error) {
	if !idPattern.MatchString(id) {
		return media.Asset{}, media.ErrNotFound
	}
	return one(r.db.Query(ctx, selectAsset, id))
}

// escapeLike makes a search term match itself in a LIKE pattern.
var escapeLike = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// listAssets takes: the search pattern, the kind, the expiry bound, the cursor's time and ID, the number
// of rows, whether only files with a duplicate are wanted and the library. The sha256 index serves the duplicates.
// The order names assets.id: a bare id is the output column there, the ID as text, which no index holds, so that
// PostgreSQL would read and sort every file of the same date, the whole library after a bulk import.
const listAssets = `SELECT ` + columns + ` FROM assets
	WHERE (filename ILIKE $1 OR alt ILIKE $1 OR credit ILIKE $1)
		AND CASE WHEN $2 IN ('', 'image', 'file') THEN $2 = '' OR ($2 = 'image') = (width > 0 AND height > 0)
			WHEN $2 = 'captions' THEN mime_type = 'text/vtt' ELSE starts_with(mime_type, $2 || '/') END
		AND ($3::date IS NULL OR expires_on < $3::date)
		AND ($4::timestamptz IS NULL OR (created_at, id) < ($4, NULLIF($5, '')::uuid))
		AND (NOT $7 OR EXISTS (SELECT 1 FROM assets other WHERE other.sha256 = assets.sha256 AND other.id <> assets.id))
		AND ($8 = '' OR library = $8)
	ORDER BY assets.created_at DESC, assets.id DESC LIMIT $6`

// Assets implements media.Repository.
func (r *Repository) Assets(ctx context.Context, q media.Query) (media.Page, error) {
	var after *time.Time
	afterID := ""
	if q.After != "" {
		created, id, err := media.ParseCursor(q.After)
		if err != nil || !idPattern.MatchString(id) {
			return media.Page{}, fmt.Errorf("%w: unreadable cursor", media.ErrInvalid)
		}
		after, afterID = &created, id
	}
	pattern := "%" + escapeLike.Replace(q.Search) + "%"
	rows, err := r.db.Query(ctx, listAssets, pattern, q.Kind, q.ExpiringBefore, after, afterID, q.Limit+1, q.DuplicatesOnly, q.Library)
	if err != nil {
		return media.Page{}, unstorable(err)
	}
	assets, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return media.Page{}, unstorable(err)
	}
	page := media.Page{Assets: assets}
	if len(assets) > q.Limit {
		page.Assets = assets[:q.Limit]
		page.Next = media.Cursor(page.Assets[q.Limit-1])
	}
	return page, nil
}

// Update implements media.Repository.
func (r *Repository) Update(ctx context.Context, a media.Asset, e audit.Event) (media.Asset, error) {
	if !idPattern.MatchString(a.ID) {
		return media.Asset{}, media.ErrNotFound
	}
	crops := a.Crops
	if crops == nil {
		crops = map[string]media.Rect{}
	}
	var data any
	if len(a.Data) > 0 {
		data = json.RawMessage(a.Data)
	}
	target := e.Target
	written, err := r.write(ctx, e, func(media.Asset) string { return target }, `
		UPDATE assets SET focal_x = $2, focal_y = $3, crops = $4, alt = $5, credit = $6, license = $7, expires_on = $8,
			data = $9, library = COALESCE(NULLIF($10, ''), library), updated_at = now()
		WHERE id = $1 RETURNING `+columns,
		a.ID, a.FocalPoint.X, a.FocalPoint.Y, crops, a.Alt, a.Credit, a.License, a.ExpiresOn, data, a.Library)
	return written, unstorable(err)
}

// Delete implements media.Repository.
func (r *Repository) Delete(ctx context.Context, id string, e audit.Event) error {
	if !idPattern.MatchString(id) {
		return media.ErrNotFound
	}
	target := e.Target
	_, err := r.write(ctx, e, func(media.Asset) string { return target }, `DELETE FROM assets WHERE id = $1 RETURNING `+columns, id)
	return err
}

// Usages implements media.Repository. An asset ID is a random UUID, so finding it anywhere in an
// entry's data is finding a reference, whatever the field or block that holds it. The working copy, the
// published copy and the scheduled revision count; older revisions and trashed entries do not.
func (r *Repository) Usages(ctx context.Context, id string) ([]media.Usage, error) {
	if !idPattern.MatchString(id) {
		return nil, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT c.handle, e.id::text, e.slug, COALESCE(e.data->>'title', ''), e.author_id, found.published
		FROM entries e
		JOIN schema_definitions c ON c.id = e.collection_id
		CROSS JOIN LATERAL (SELECT
			strpos(e.data::text, $1) > 0 AS working,
			COALESCE(strpos(e.published_data::text, $1) > 0, false) OR EXISTS (
				SELECT 1 FROM entry_revisions r
				WHERE r.entry_id = e.id AND r.number = e.scheduled_revision AND strpos(r.data::text, $1) > 0) AS published
		) AS found
		WHERE e.deleted_at IS NULL AND (found.working OR found.published)
		ORDER BY c.handle, e.slug`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (media.Usage, error) {
		var u media.Usage
		err := row.Scan(&u.Collection, &u.EntryID, &u.Slug, &u.Title, &u.AuthorID, &u.Published)
		return u, err
	})
}

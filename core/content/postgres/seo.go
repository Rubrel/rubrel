package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/seo"
)

// SEO is the seo.Store on PostgreSQL. It lives with the content adapter because it reads the same
// tables.
type SEO struct{ *Repository }

// NewSEO returns the store on db.
func NewSEO(db *database.Pool) SEO { return SEO{NewRepository(db)} }

var _ seo.Store = SEO{}

// settingsKey is the row of site_settings this store owns.
const settingsKey = "seo"

// Settings implements seo.Store.
func (s SEO) Settings(ctx context.Context) (json.RawMessage, error) {
	var value json.RawMessage
	err := s.db.QueryRow(ctx, `SELECT value FROM site_settings WHERE key = $1`, settingsKey).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return value, translate(err)
}

// SaveSettings implements seo.Store.
func (s SEO) SaveSettings(ctx context.Context, settings json.RawMessage, ev audit.Event) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO site_settings (key, value) VALUES ($1, $2)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = now()`, settingsKey, settings)
		if err != nil {
			return err
		}
		return record(ctx, tx, ev)
	})
}

const selectRedirects = `SELECT 'manual-' || id, from_path, to_path, status, created_at FROM redirects`

const (
	listRedirects  = selectRedirects + ` ORDER BY from_path`
	redirectByPath = selectRedirects + ` WHERE from_path = $1`
)

func scanRedirect(row pgx.CollectableRow) (seo.Redirect, error) {
	var r seo.Redirect
	err := row.Scan(&r.ID, &r.From, &r.To, &r.Status, &r.CreatedAt)
	return r, err
}

// Redirects implements seo.Store.
func (s SEO) Redirects(ctx context.Context) ([]seo.Redirect, error) {
	rows, _ := s.db.Query(ctx, listRedirects)
	all, err := pgx.CollectRows(rows, scanRedirect)
	return all, translate(err)
}

// RedirectFrom implements seo.Store.
func (s SEO) RedirectFrom(ctx context.Context, path string) (seo.Redirect, bool, error) {
	rows, _ := s.db.Query(ctx, redirectByPath, path)
	r, err := pgx.CollectExactlyOneRow(rows, scanRedirect)
	return found(r, err)
}

// found turns a lookup of one row into "there is none" rather than an error.
func found[T any](v T, err error) (T, bool, error) {
	var none T
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return none, false, nil
	case err != nil:
		return none, false, translate(err)
	}
	return v, true, nil
}

// redirectLock serializes the writes of redirects, so that two of them cannot make a chain between
// them. The value is arbitrary but must stay stable.
const redirectLock = 7_301_964_119

// AddRedirect implements seo.Store.
func (s SEO) AddRedirect(ctx context.Context, r seo.Redirect, ev audit.Event) (seo.Redirect, error) {
	var out seo.Redirect
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, redirectLock); err != nil {
			return err
		}
		rows, _ := tx.Query(ctx, `INSERT INTO redirects (from_path, to_path, status)
			SELECT $1, $2, $3 WHERE NOT EXISTS (SELECT 1 FROM redirects WHERE from_path = $2 OR to_path = $1)
			ON CONFLICT (from_path) DO NOTHING
			RETURNING 'manual-' || id, from_path, to_path, status, created_at`, r.From, r.To, r.Status)
		var err error
		if out, err = pgx.CollectExactlyOneRow(rows, scanRedirect); err != nil {
			return err
		}
		return record(ctx, tx, ev)
	})
	if errors.Is(err, content.ErrNotFound) {
		return out, seo.ErrConflict
	}
	return out, err
}

// DeleteRedirect implements seo.Store.
func (s SEO) DeleteRedirect(ctx context.Context, id int64, ev audit.Event) error {
	return s.remove(ctx, `DELETE FROM redirects WHERE id = $1`, id, ev)
}

// DeleteMove implements seo.Store.
func (s SEO) DeleteMove(ctx context.Context, id int64, ev audit.Event) error {
	return s.remove(ctx, `DELETE FROM slug_history WHERE id = $1`, id, ev)
}

func (s SEO) remove(ctx context.Context, sql string, id int64, ev audit.Event) error {
	err := s.removeAudited(ctx, ev, sql, id)
	if errors.Is(err, content.ErrNotFound) {
		return seo.ErrNotFound
	}
	return err
}

// online keeps the entries the public sees.
const online = `e.published_revision IS NOT NULL AND e.deleted_at IS NULL AND (e.unpublish_at IS NULL OR e.unpublish_at > now())`

const selectMoves = `SELECT h.id, coalesce(d.settings->>'url_pattern', ''), h.locale, h.slug, e.published_locale,
		e.published_slug, h.created_at
	FROM slug_history h
	JOIN entries e ON e.id = h.entry_id
	JOIN schema_definitions d ON d.id = h.collection_id
	WHERE ` + online

const (
	latestMoves = selectMoves + ` ORDER BY h.created_at DESC, h.id DESC LIMIT 1000`
	moveByPath  = selectMoves + ` AND d.kind = 'collection' AND d.handle = $1 AND h.locale = $2 AND h.slug = $3`
)

func scanMove(row pgx.CollectableRow) (seo.Move, error) {
	var m seo.Move
	err := row.Scan(&m.ID, &m.URLPattern, &m.FromLocale, &m.FromSlug, &m.ToLocale, &m.ToSlug, &m.CreatedAt)
	return m, err
}

// Moves implements seo.Store.
func (s SEO) Moves(ctx context.Context) ([]seo.Move, error) {
	rows, _ := s.db.Query(ctx, latestMoves)
	all, err := pgx.CollectRows(rows, scanMove)
	return all, translate(err)
}

// MoveFrom implements seo.Store.
func (s SEO) MoveFrom(ctx context.Context, collection, locale, slug string) (seo.Move, bool, error) {
	rows, _ := s.db.Query(ctx, moveByPath, collection, locale, slug)
	m, err := pgx.CollectExactlyOneRow(rows, scanMove)
	return found(m, err)
}

// listed keeps the published entries that search engines may list.
const listed = ` FROM entries e JOIN schema_definitions d ON d.id = e.collection_id
	WHERE ` + online + ` AND d.kind = 'collection' AND d.handle = ANY($1)
		AND (e.published_data->'seo'->>'noindex') IS DISTINCT FROM 'true'
		AND coalesce(e.published_data->'seo'->>'canonical', '') = ''`

const (
	selectPages = `SELECT d.handle, e.published_locale, e.published_slug,
		coalesce(e.published_data->>'title', ''), jsonb_build_object('seo', e.published_data->'seo'), e.published_at,
		coalesce(e.translation_group::text, '')` +
		listed + ` ORDER BY d.handle, e.published_at DESC, e.id OFFSET $2 LIMIT $3`
	selectAlternates = `SELECT d.handle, e.published_locale, e.published_slug, '', '{}'::jsonb, e.published_at,
		e.translation_group::text` + listed + ` AND e.translation_group = ANY($2::uuid[])`
	countPages   = `SELECT count(*)` + listed
	listListings = `SELECT DISTINCT d.handle, e.published_locale` + listed + ` ORDER BY 1, 2`
)

// Pages implements seo.Store.
func (s SEO) Pages(ctx context.Context, collections []string, offset, limit int) ([]seo.Page, error) {
	rows, _ := s.db.Query(ctx, selectPages, collections, offset, limit)
	all, err := pgx.CollectRows(rows, scanPage)
	return all, translate(err)
}

// Alternates implements seo.Store.
func (s SEO) Alternates(ctx context.Context, collections, groups []string) ([]seo.Page, error) {
	rows, _ := s.db.Query(ctx, selectAlternates, collections, groups)
	all, err := pgx.CollectRows(rows, scanPage)
	return all, translate(err)
}

func scanPage(row pgx.CollectableRow) (seo.Page, error) {
	var p seo.Page
	var data json.RawMessage
	err := row.Scan(&p.Collection, &p.Locale, &p.Slug, &p.Title, &data, &p.ModifiedAt, &p.Group)
	p.SEO = content.SEOOf(data)
	return p, err
}

// CountPages implements seo.Store.
func (s SEO) CountPages(ctx context.Context, collections []string) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, countPages, collections).Scan(&n)
	return n, translate(err)
}

// Listings implements seo.Store.
func (s SEO) Listings(ctx context.Context, collections []string) ([]seo.Listing, error) {
	rows, _ := s.db.Query(ctx, listListings, collections)
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[seo.Listing])
	return all, translate(err)
}

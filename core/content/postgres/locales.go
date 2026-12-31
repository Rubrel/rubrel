package postgres

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
)

// The languages of a site and the translations of an entry (F-I18N-01, ADR 0091).

// Locales implements content.Repository.
func (r *Repository) Locales(ctx context.Context) (content.Locales, error) {
	var l content.Locales
	raw, err := r.setting(ctx, "locales")
	if err != nil || raw == nil {
		return l, err
	}
	return l, json.Unmarshal(raw, &l)
}

// SaveLocales implements content.Repository.
func (r *Repository) SaveLocales(ctx context.Context, l content.Locales, ev audit.Event) error {
	return r.saveSetting(ctx, "locales", l, ev)
}

// LocaleUse implements content.Repository.
func (r *Repository) LocaleUse(ctx context.Context) (content.LocaleUse, error) {
	var use content.LocaleUse
	err := r.db.QueryRow(ctx, `SELECT
			coalesce(array_agg(DISTINCT locale) || array_agg(DISTINCT published_locale) FILTER (WHERE published_locale IS NOT NULL), '{}'),
			coalesce(array_agg(DISTINCT published_locale) FILTER (WHERE published_locale IS NOT NULL), '{}')
		FROM entries WHERE deleted_at IS NULL`).Scan(&use.Entries, &use.Online)
	return use, translate(err)
}

const byLocale = ` AND e.translation_group = ANY($1::uuid[]) ORDER BY e.locale, e.id`

// Translations implements content.Repository.
func (r *Repository) Translations(ctx context.Context, groups []string, published bool) ([]content.Entry, error) {
	query := selectEntries + byLocale
	if published {
		query = selectPublished + byLocale
	}
	rows, _ := r.db.Query(ctx, query, groups)
	all, err := pgx.CollectRows(rows, scanEntry)
	return all, translate(err)
}

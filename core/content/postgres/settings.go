package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/embeds"
)

// setting reads a row of site_settings, nil when nothing was saved.
func (r *Repository) setting(ctx context.Context, key string) (json.RawMessage, error) {
	var value json.RawMessage
	err := r.db.QueryRow(ctx, `SELECT value FROM site_settings WHERE key = $1`, key).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return value, translate(err)
}

// saveSetting replaces a row of site_settings and records the change.
func (r *Repository) saveSetting(ctx context.Context, key string, value any, ev audit.Event) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO site_settings (key, value) VALUES ($1, $2)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = now()`, key, value); err != nil {
			return err
		}
		return record(ctx, tx, ev)
	})
}

// Embeds is the embeds.Store on PostgreSQL.
type Embeds struct{ *Repository }

// NewEmbeds returns the store on db.
func NewEmbeds(db *database.Pool) Embeds { return Embeds{NewRepository(db)} }

var _ embeds.Store = Embeds{}

// Settings implements embeds.Store.
func (s Embeds) Settings(ctx context.Context) (json.RawMessage, error) {
	return s.setting(ctx, "embeds")
}

// SaveSettings implements embeds.Store.
func (s Embeds) SaveSettings(ctx context.Context, settings json.RawMessage, ev audit.Event) error {
	return s.saveSetting(ctx, "embeds", settings, ev)
}

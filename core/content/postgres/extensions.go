package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/permission"
)

// Extensions is the extension.Store on PostgreSQL, which it does not import: core/help, on which the
// modules rest, is tested with this package. The acceptances are one row of site_settings, whose
// document has a key for each module (ADR 0100).
type Extensions struct{ repo *Repository }

// NewExtensions returns the store on db.
func NewExtensions(db *database.Pool) Extensions { return Extensions{NewRepository(db)} }

// Acceptances implements extension.Store.
func (s Extensions) Acceptances(ctx context.Context) (json.RawMessage, error) {
	var value json.RawMessage
	err := s.repo.db.QueryRow(ctx, `SELECT value FROM site_settings WHERE key = 'extensions'`).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return value, translate(err)
}

// Accept implements extension.Store. The other modules' keys are not touched, so two people who accept
// two modules at once both succeed.
func (s Extensions) Accept(ctx context.Context, module string, acceptance json.RawMessage, e audit.Event) error {
	return s.repo.inTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO site_settings (key, value) VALUES ('extensions', jsonb_build_object($1::text, $2::jsonb))
			ON CONFLICT (key) DO UPDATE SET value = site_settings.value || excluded.value, updated_at = now()`, module, acceptance)
		if err != nil {
			return err
		}
		return record(ctx, tx, e)
	})
}

// Withdraw implements extension.Store.
func (s Extensions) Withdraw(ctx context.Context, module string, e audit.Event) error {
	return s.repo.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE site_settings SET value = value - $1::text, updated_at = now() WHERE key = 'extensions' AND value ? $1::text`, module)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return permission.ErrNotFound
		}
		return record(ctx, tx, e)
	})
}

// Record implements extension.Store.
func (s Extensions) Record(ctx context.Context, e audit.Event) error {
	return s.repo.inTx(ctx, func(tx pgx.Tx) error { return record(ctx, tx, e) })
}

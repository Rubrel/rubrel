package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/content"
)

// give adds the grants of a new collection to their roles and bumps the roles' versions, so that
// their holders have them at the next request (ADR 0013).
func give(ctx context.Context, tx pgx.Tx, grants []content.RoleGrant) error {
	roles := make([]string, len(grants))
	for i, g := range grants {
		roles[i] = g.Role
		if _, err := tx.Exec(ctx, `INSERT INTO permissions (role_id, permission, scope)
			SELECT id, $2, $3 FROM roles WHERE handle = $1 ON CONFLICT (role_id, permission) DO NOTHING`,
			g.Role, g.Permission.String(), g.Scope); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `UPDATE roles SET version = version + 1, updated_at = now() WHERE handle = ANY($1)`, roles)
	return err
}

// takeBack removes what roles held on a deleted collection, so that a new one of the same handle
// starts from nothing. A handle holds no LIKE wildcard.
func takeBack(ctx context.Context, tx pgx.Tx, handle string) error {
	_, err := tx.Exec(ctx, `WITH granted AS (
			DELETE FROM permissions WHERE permission LIKE 'entries:' || $1 || '.%' RETURNING role_id),
		ruled AS (DELETE FROM field_rules WHERE collection = $1 RETURNING role_id)
		UPDATE roles SET version = version + 1, updated_at = now()
		WHERE id IN (SELECT role_id FROM granted UNION SELECT role_id FROM ruled)`, handle)
	return err
}

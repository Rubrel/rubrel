package postgres

import (
	"context"
	"encoding/json"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/permission"
)

var _ accounts.Store = (*Store)(nil)

const selectAccounts = `SELECT u.id::text, u.email, u.name, u.agent, u.disabled_at, u.created_at,
	ARRAY(SELECT r.handle FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id ORDER BY r.handle),
	EXISTS (SELECT 1 FROM api_tokens t WHERE t.owner_id = u.id AND t.kind = 'pat')
		OR EXISTS (SELECT 1 FROM passkeys p WHERE p.user_id = u.id)
		OR EXISTS (SELECT 1 FROM passwords p WHERE p.user_id = u.id)
		OR EXISTS (SELECT 1 FROM identities i WHERE i.user_id = u.id),
	(SELECT i.expires_at FROM invitations i WHERE i.user_id = u.id AND i.expires_at > now())
	FROM users u`

const (
	selectAllAccounts = selectAccounts + ` ORDER BY lower(u.name), u.id`
	selectOneAccount  = selectAccounts + ` WHERE u.id = $1`
)

func scanAccount(row pgx.CollectableRow) (accounts.Account, error) {
	var a accounts.Account
	var disabled, invited *time.Time
	err := row.Scan(&a.ID, &a.Email, &a.Name, &a.Agent, &disabled, &a.CreatedAt, &a.Roles, &a.SignedUp, &invited)
	a.DisabledAt, a.InvitedUntil = orZero(disabled), orZero(invited)
	return a, err
}

// Accounts implements accounts.Store.
func (s *Store) Accounts(ctx context.Context) ([]accounts.Account, error) {
	rows, _ := s.db.Query(ctx, selectAllAccounts)
	return pgx.CollectRows(rows, scanAccount)
}

// Account implements accounts.Store.
func (s *Store) Account(ctx context.Context, id string) (accounts.Account, error) {
	rows, _ := s.db.Query(ctx, selectOneAccount, id)
	a, err := pgx.CollectExactlyOneRow(rows, scanAccount)
	return a, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// change runs one write and appends its event in the same transaction.
func (s *Store) change(ctx context.Context, e audit.Event, write func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := write(tx); err != nil {
			return err
		}
		return record(ctx, tx, e)
	})
	return translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// changeOne is a change made of one statement that must change a row.
func (s *Store) changeOne(ctx context.Context, e audit.Event, query string, args ...any) error {
	return s.change(ctx, e, func(tx pgx.Tx) error { return one(ctx, tx, query, args...) })
}

// one runs a statement that must change a row.
func one(ctx context.Context, tx pgx.Tx, query string, args ...any) error {
	tag, err := tx.Exec(ctx, query, args...)
	if err == nil && tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

const (
	// lockUnrestricted serializes every change that could remove a technical administrator.
	lockUnrestricted = `SELECT id FROM roles WHERE unrestricted ORDER BY id FOR UPDATE`
	// countAdministrators counts the enabled accounts holding an unrestricted role that have signed up,
	// and those among them able to sign in today.
	countAdministrators = `SELECT count(*) FILTER (WHERE EXISTS (SELECT 1 FROM api_tokens t WHERE t.owner_id = u.id AND t.kind = 'pat')
			OR EXISTS (SELECT 1 FROM passkeys p WHERE p.user_id = u.id)
			OR EXISTS (SELECT 1 FROM passwords p WHERE p.user_id = u.id)
			OR EXISTS (SELECT 1 FROM identities i WHERE i.user_id = u.id)),
		count(*) FILTER (WHERE EXISTS (SELECT 1 FROM api_tokens t WHERE t.owner_id = u.id AND t.kind = 'pat'
				AND t.revoked_at IS NULL AND t.expires_at > now())
			OR EXISTS (SELECT 1 FROM passkeys p WHERE p.user_id = u.id)
			OR (EXISTS (SELECT 1 FROM passwords p WHERE p.user_id = u.id) AND ` + signInOn + `))
		FROM users u WHERE u.disabled_at IS NULL
		AND EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id AND r.unrestricted)`
)

// administrators is how many technical administrators are left.
type administrators struct{ signedUp, able int }

func countThem(ctx context.Context, tx pgx.Tx) (n administrators, err error) {
	err = tx.QueryRow(ctx, countAdministrators).Scan(&n.signedUp, &n.able)
	return n, err
}

// keepingAnAdministrator runs a change and refuses it when it removes the last technical administrator:
// the last one who ever signed up, or the last one able to sign in today (ADR 0052).
func keepingAnAdministrator(ctx context.Context, tx pgx.Tx, change func() error) error {
	if _, err := tx.Exec(ctx, lockUnrestricted); err != nil {
		return err
	}
	before, err := countThem(ctx, tx)
	if err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	after, err := countThem(ctx, tx)
	if err != nil {
		return err
	}
	if (before.signedUp > 0 && after.signedUp == 0) || (before.able > 0 && after.able == 0) {
		return permission.ErrLastAdmin
	}
	return nil
}

// CreateAccount implements accounts.Store.
func (s *Store) CreateAccount(ctx context.Context, a accounts.NewAccount, roleIDs []int64, invitation *accounts.Invitation, e audit.Event) (string, error) {
	var id string
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO users (email, name, agent) VALUES ($1, $2, $3) RETURNING id::text`,
			a.Email, a.Name, a.Agent).Scan(&id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_roles (user_id, role_id) SELECT $1, unnest($2::bigint[])`, id, roleIDs); err != nil {
			return err
		}
		if invitation != nil {
			if err := invite(ctx, tx, id, *invitation); err != nil {
				return err
			}
		}
		e.Target = id
		return record(ctx, tx, e)
	})
	return id, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

func invite(ctx context.Context, tx pgx.Tx, id string, i accounts.Invitation) error {
	_, err := tx.Exec(ctx, `INSERT INTO invitations (user_id, hash, expires_at) VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE SET hash = excluded.hash, expires_at = excluded.expires_at`, id, i.Hash, i.ExpiresAt)
	return err
}

// Invite implements accounts.Store.
func (s *Store) Invite(ctx context.Context, id string, i accounts.Invitation, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error { return invite(ctx, tx, id, i) })
}

// Rename implements accounts.Store.
func (s *Store) Rename(ctx context.Context, id, name string, e audit.Event) error {
	return s.changeOne(ctx, e, `UPDATE users SET name = $2 WHERE id = $1`, id, name)
}

// SetDisabled implements accounts.Store.
func (s *Store) SetDisabled(ctx context.Context, id string, disabled bool, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		return keepingAnAdministrator(ctx, tx, func() error {
			err := one(ctx, tx, `UPDATE users SET disabled_at = CASE WHEN $2 THEN coalesce(disabled_at, now()) END
				WHERE id = $1`, id, disabled)
			if err != nil || !disabled {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, id); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `DELETE FROM invitations WHERE user_id = $1`, id)
			return err
		})
	})
}

// redeemCode consumes a sign-in code or a recovery code. With an authenticator app, a recovery code only
// stands in for its codes (ADR 0096): were it a way in too, two codes of one list would be both factors. For an account that may not sign in it finds
// no row, and the transaction keeps the code.
const redeemCode = `WITH invited AS (DELETE FROM invitations WHERE hash = $1 AND expires_at > $2 RETURNING user_id),
	recovered AS (DELETE FROM recovery_codes c WHERE hash = $1
		AND NOT EXISTS (SELECT 1 FROM totp_factors f WHERE f.user_id = c.user_id AND f.secret IS NOT NULL) RETURNING user_id)
	SELECT u.id::text, c.recovery
	FROM (SELECT user_id, false AS recovery FROM invited UNION ALL SELECT user_id, true FROM recovered) c
	JOIN users u ON u.id = c.user_id
	WHERE u.disabled_at IS NULL AND NOT u.agent`

// RedeemInvitation implements auth.SessionStore.
func (s *Store) RedeemInvitation(ctx context.Context, codeHash []byte, now time.Time, t auth.Token, tokenHash []byte, e audit.Event) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var recovery bool
		err := tx.QueryRow(ctx, redeemCode, codeHash, now).Scan(&t.OwnerID, &recovery)
		if recovery {
			e.Action = "accounts.recover"
		}
		if err != nil {
			return err
		}
		var tokenID string
		err = tx.QueryRow(ctx, `INSERT INTO api_tokens (kind, owner_id, name, display_prefix, hash, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id::text`,
			t.Kind, t.OwnerID, t.Name, t.DisplayPrefix, tokenHash, t.ExpiresAt).Scan(&tokenID)
		if err != nil {
			return err
		}
		e.Actor.ID, e.Target = t.OwnerID, tokenID
		return record(ctx, tx, e)
	})
	return translate(err, auth.ErrNotFound, auth.ErrInvalid)
}

// RoleSummaries implements accounts.Store.
func (s *Store) RoleSummaries(ctx context.Context) ([]accounts.RoleSummary, error) {
	rows, _ := s.db.Query(ctx, summarizeRoles)
	type counted struct {
		ID       int64
		Accounts int
		Chosen   *bool
		Asks     bool
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[counted])
	if err != nil {
		return nil, err
	}
	out := make([]accounts.RoleSummary, len(all))
	for i, c := range all {
		out[i].Accounts, out[i].SecondFactor, out[i].NeedsSecondFactor = c.Accounts, c.Chosen, c.Asks
		if out[i].Role, err = s.Role(ctx, c.ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// DeleteRole implements accounts.Store: the foreign key of user_roles refuses a role still held.
func (s *Store) DeleteRole(ctx context.Context, id int64, e audit.Event) error {
	err := s.change(ctx, e, func(tx pgx.Tx) error {
		var held bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_roles WHERE role_id = $1)`, id).Scan(&held); err != nil {
			return err
		}
		if held {
			return permission.ErrConflict
		}
		return one(ctx, tx, `DELETE FROM roles WHERE id = $1`, id)
	})
	return err
}

// Sessions implements accounts.Store: the sessions that still open.
func (s *Store) Sessions(ctx context.Context, userID string, now time.Time) ([]accounts.Session, error) {
	rows, _ := s.db.Query(ctx, `SELECT s.id::text, CASE WHEN s.token_id IS NOT NULL THEN 'token' WHEN s.password_id IS NOT NULL THEN 'password'
		WHEN s.identity_id IS NOT NULL THEN 'sso' ELSE 'passkey' END,
			s.user_agent, s.address, s.created_at, s.last_seen_at, s.expires_at
		FROM sessions s LEFT JOIN api_tokens t ON t.id = s.token_id
		WHERE s.user_id = $1 AND s.expires_at > $2 AND s.last_seen_at > $3
			AND t.revoked_at IS NULL AND (t.expires_at IS NULL OR t.expires_at > $2)
		ORDER BY s.last_seen_at DESC, s.id`, userID, now, now.Add(-auth.SessionIdle))
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (accounts.Session, error) {
		var v accounts.Session
		var from *netip.Addr
		err := row.Scan(&v.ID, &v.Method, &v.UserAgent, &from, &v.CreatedAt, &v.LastSeenAt, &v.ExpiresAt)
		if from != nil {
			v.Address = *from
		}
		return v, err
	})
	return all, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// EndSession implements accounts.Store.
func (s *Store) EndSession(ctx context.Context, userID, sessionID string, e audit.Event) error {
	return s.changeOne(ctx, e, `DELETE FROM sessions WHERE user_id = $1 AND id = $2`, userID, sessionID)
}

// EndSessions implements accounts.Store.
func (s *Store) EndSessions(ctx context.Context, userID, keep string, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND id::text <> $2`, userID, keep)
		return err
	})
}

// selectAudit filters with constant SQL: each parameter left empty filters nothing.
const selectAudit = `SELECT a.id, a.occurred_at, a.actor_kind, a.actor_id,
		coalesce(u.name, t.name || ' (' || o.name || ')', ''), a.action, a.target, coalesce(x.name, ''),
		a.request_id, a.address, a.detail
	FROM audit_log a
	LEFT JOIN users u ON a.actor_kind IN ('user', 'agent') AND u.id::text = a.actor_id
	LEFT JOIN api_tokens t ON a.actor_kind = 'token' AND t.id::text = a.actor_id
	LEFT JOIN users o ON o.id = t.owner_id
	LEFT JOIN users x ON x.id::text = a.target
	WHERE ($1 = '' OR a.actor_id = $1 OR strpos(lower(coalesce(u.name, o.name, '')), lower($1)) > 0)
		AND ($2 = '' OR starts_with(a.action, $2))
		AND ($3 = '' OR strpos(a.target, $3) > 0)
		AND CASE $4
			WHEN 'sign-ins' THEN starts_with(a.action, 'session.') OR a.action = 'accounts.redeem'
			WHEN 'publishing' THEN a.action ~
				'^entries\.(submit|return|publish|schedule|unpublish|scheduleUnpublish|cancelSchedule|archive|unarchive)$'
			WHEN 'accounts' THEN a.action ~ '^(accounts|roles|tokens|sessions|passkeys|users)\.'
			WHEN 'schema' THEN a.action ~ '^(collections|schema)\.'
			WHEN 'ai' THEN a.actor_kind = 'agent' OR a.detail @> '{"ai": true}'
			ELSE true END
		AND (NOT $5 OR a.detail @> '{"outcome": "refused"}' OR a.action ~ 'Refused$')
		AND ($6::timestamptz IS NULL OR a.occurred_at >= $6)
		AND ($7::timestamptz IS NULL OR a.occurred_at < $7)
		AND ($8::bigint = 0 OR a.id < $8::bigint)
	ORDER BY a.id DESC LIMIT $9`

// AuditLog implements accounts.Store: one line more than a page, so the caller knows of a next one.
func (s *Store) AuditLog(ctx context.Context, f accounts.Filter) ([]accounts.Line, error) {
	rows, _ := s.db.Query(ctx, selectAudit, f.Actor, f.Action, f.Target, string(f.Category), f.Refused,
		nullTime(f.Since), nullTime(f.Until), f.Before, accounts.AuditPage+1)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (accounts.Line, error) {
		var l accounts.Line
		var from *netip.Addr
		var detail json.RawMessage
		err := row.Scan(&l.ID, &l.At, &l.ActorKind, &l.ActorID, &l.ActorName, &l.Action, &l.Target, &l.TargetName,
			&l.RequestID, &from, &detail)
		if from != nil {
			l.Address = *from
		}
		l.Detail = detail
		return l, err
	})
}

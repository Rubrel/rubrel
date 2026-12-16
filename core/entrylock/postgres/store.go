// Package postgres keeps the locks of entries in PostgreSQL (ADR 0080). Every comparison of time is
// made by the database, so that several instances of the server agree on what has expired.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/entrylock"
	"github.com/rubrel/rubrel/core/permission"
)

// Store implements entrylock.Store on a connection pool.
type Store struct{ db *pgxpool.Pool }

var _ entrylock.Store = (*Store)(nil)

// New returns a store using db. Run database.Migrate first.
func New(db *pgxpool.Pool) *Store { return &Store{db: db} }

const columns = `l.user_id::text, l.tab, l.holder_name, l.acquired_at, l.heartbeat_at`

// claim is one statement, so that the answer is never torn by a lock released in between: it writes
// the lock when the entry is in the collection and the lock is free, expired or the window's own, and
// returns it with true; otherwise it returns the lock that stands, with false. No row is an entry that
// is not there. A window's own claim keeps the time it first took the lock.
const claim = `
WITH target AS (
    SELECT e.id FROM entries e JOIN schema_definitions c ON c.id = e.collection_id
     WHERE e.id = $2::uuid AND c.handle = $1 AND e.deleted_at IS NULL
), claimed AS (
    INSERT INTO entry_locks AS l (entry_id, user_id, tab, holder_name)
    SELECT id, $3::uuid, $4, $5 FROM target
    ON CONFLICT (entry_id) DO UPDATE
       SET user_id = EXCLUDED.user_id, tab = EXCLUDED.tab, holder_name = EXCLUDED.holder_name,
           acquired_at = CASE WHEN l.user_id = EXCLUDED.user_id AND l.tab = EXCLUDED.tab THEN l.acquired_at ELSE now() END,
           heartbeat_at = now()
     WHERE (l.user_id = EXCLUDED.user_id AND l.tab = EXCLUDED.tab) OR l.heartbeat_at < now() - make_interval(secs => $6)
    RETURNING ` + columns + `
)
SELECT *, true FROM claimed
UNION ALL
SELECT ` + columns + `, false FROM entry_locks l JOIN target ON target.id = l.entry_id WHERE NOT EXISTS (SELECT 1 FROM claimed)`

const take = `
UPDATE entry_locks l SET user_id = $3::uuid, tab = $4, holder_name = $5, acquired_at = now(), heartbeat_at = now()
 WHERE l.entry_id = (SELECT e.id FROM entries e JOIN schema_definitions c ON c.id = e.collection_id
                      WHERE e.id = $2::uuid AND c.handle = $1 AND e.deleted_at IS NULL)
RETURNING ` + columns

func scan(row pgx.CollectableRow) (entrylock.Lock, error) {
	var l entrylock.Lock
	err := row.Scan(&l.UserID, &l.Tab, &l.Name, &l.Since, &l.Beat)
	return l, err
}

type claimed struct {
	entrylock.Lock
	held bool
}

func scanClaim(row pgx.CollectableRow) (c claimed, err error) {
	err = row.Scan(&c.UserID, &c.Tab, &c.Name, &c.Since, &c.Beat, &c.held)
	return c, err
}

// notFound makes an entry that is missing, or an identifier that is none, an entry that does not exist.
func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) || isBadID(err) {
		return permission.ErrNotFound
	}
	return err
}

// Claim implements entrylock.Store.
func (s *Store) Claim(ctx context.Context, collection, entryID string, who entrylock.Who, ttl time.Duration) (entrylock.Lock, bool, error) {
	var c claimed
	var err error
	// The statement reads one snapshot. A window that lost to another inserting the lock at the same
	// moment saw no lock to report: the statement run again does (an entry that is not there says so twice).
	for range 2 {
		rows, _ := s.db.Query(ctx, claim, collection, entryID, who.UserID, who.Tab, who.Name, ttl.Seconds())
		if c, err = pgx.CollectExactlyOneRow(rows, scanClaim); !errors.Is(err, pgx.ErrNoRows) {
			break
		}
	}
	return c.Lock, c.held, notFound(err)
}

// Take implements entrylock.Store.
func (s *Store) Take(ctx context.Context, collection, entryID string, who entrylock.Who) (entrylock.Lock, error) {
	rows, _ := s.db.Query(ctx, take, collection, entryID, who.UserID, who.Tab, who.Name)
	lock, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		// Nobody held it, or the entry is not there: a claim tells which.
		lock, _, err = s.Claim(ctx, collection, entryID, who, entrylock.TTL)
	}
	return lock, notFound(err)
}

// Release implements entrylock.Store.
func (s *Store) Release(ctx context.Context, entryID string, who entrylock.Who) error {
	_, err := s.db.Exec(ctx, `DELETE FROM entry_locks WHERE entry_id = $1::uuid AND user_id = $2::uuid AND tab = $3`, entryID, who.UserID, who.Tab)
	return notFound(err)
}

// isBadID reports an identifier PostgreSQL could not read as a UUID.
func isBadID(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "22P02"
}

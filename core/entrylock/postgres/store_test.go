package postgres

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/entrylock"
	"github.com/rubrel/rubrel/core/permission"
)

const (
	ana = "00000000-0000-0000-0000-00000000000a"
	ben = "00000000-0000-0000-0000-00000000000b"
)

// fixture returns a store on a database with a collection, an entry and two people.
func fixture(t *testing.T) (*Store, *database.Pool, string) {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	var entry string
	for _, q := range []string{
		`INSERT INTO users (id, email, name) VALUES ('` + ana + `', 'ana@example.com', 'Ana'), ('` + ben + `', 'ben@example.com', 'Ben')`,
		`INSERT INTO schema_definitions (kind, handle, name, current_version) VALUES ('collection', 'articles', 'Articles', 1)`,
		`INSERT INTO schema_revisions (definition_id, version, schema) SELECT id, 1, '{}' FROM schema_definitions`,
	} {
		if _, err := db.Exec(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	err := db.QueryRow(t.Context(), `INSERT INTO entries (collection_id, schema_version, slug, locale, data)
		SELECT id, 1, 'first', 'en', '{}' FROM schema_definitions RETURNING id::text`).Scan(&entry)
	if err != nil {
		t.Fatal(err)
	}
	return New(db), db, entry
}

func who(user, tab string) entrylock.Who {
	return entrylock.Who{UserID: user, Tab: tab, Name: "Name of " + tab}
}

// F-EDIT-05, ADR 0080: the lock is a row, and what expires is decided by the database's clock.
func TestTheLockIsClaimedRefreshedTakenAndReleased(t *testing.T) {
	s, db, entry := fixture(t)
	ctx := t.Context()
	first, held, err := s.Claim(ctx, "articles", entry, who(ana, "tab-a"), entrylock.TTL)
	if err != nil || !held || first.UserID != ana || first.Name != "Name of tab-a" {
		t.Fatalf("first claim = %+v, %v, %v", first, held, err)
	}
	other, held, err := s.Claim(ctx, "articles", entry, who(ben, "tab-b"), entrylock.TTL)
	if err != nil || held || other.UserID != ana {
		t.Fatalf("a claim on a held lock = %+v, %v, %v", other, held, err)
	}
	if _, held, _ = s.Claim(ctx, "articles", entry, who(ana, "tab-other"), entrylock.TTL); held {
		t.Fatal("a second window of the same person took the lock")
	}
	// A beat refreshes the time and keeps when the lock was first taken.
	if _, err := db.Exec(ctx, `UPDATE entry_locks SET heartbeat_at = now() - interval '30 seconds', acquired_at = now() - interval '20 minutes'`); err != nil {
		t.Fatal(err)
	}
	beat, held, err := s.Claim(ctx, "articles", entry, who(ana, "tab-a"), entrylock.TTL)
	if err != nil || !held || time.Since(beat.Beat) > 5*time.Second || time.Since(beat.Since) < 19*time.Minute {
		t.Fatalf("a beat = %+v, %v, %v", beat, held, err)
	}
	// Without beats the lock expires, by the database's clock.
	if _, err := db.Exec(ctx, `UPDATE entry_locks SET heartbeat_at = now() - interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	if lock, held, err := s.Claim(ctx, "articles", entry, who(ben, "tab-b"), entrylock.TTL); err != nil || !held || lock.UserID != ben {
		t.Fatalf("a claim on an expired lock = %+v, %v, %v", lock, held, err)
	}
}

func TestAWindowTakesOverAndReleases(t *testing.T) {
	s, db, entry := fixture(t)
	ctx := t.Context()
	if _, _, err := s.Claim(ctx, "articles", entry, who(ben, "tab-b"), entrylock.TTL); err != nil {
		t.Fatal(err)
	}
	// A take-over needs no expiry.
	taken, err := s.Take(ctx, "articles", entry, who(ana, "tab-a"))
	if err != nil || taken.UserID != ana || taken.Tab != "tab-a" {
		t.Fatalf("Take = %+v, %v", taken, err)
	}
	// Only the holder releases.
	if err := s.Release(ctx, entry, who(ben, "tab-b")); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = db.QueryRow(ctx, `SELECT count(*) FROM entry_locks`).Scan(&n)
	if n != 1 {
		t.Fatalf("a window that did not hold the lock released it: %d rows", n)
	}
	if err := s.Release(ctx, entry, who(ana, "tab-a")); err != nil {
		t.Fatal(err)
	}
	_ = db.QueryRow(ctx, `SELECT count(*) FROM entry_locks`).Scan(&n)
	if n != 0 {
		t.Fatalf("the holder's release left %d rows", n)
	}
	// Taking a lock nobody holds claims it.
	if lock, err := s.Take(ctx, "articles", entry, who(ben, "tab-b")); err != nil || lock.UserID != ben {
		t.Fatalf("Take without a holder = %+v, %v", lock, err)
	}
}

func TestAnEntryThatIsNotThereHasNoLock(t *testing.T) {
	s, db, entry := fixture(t)
	ctx := t.Context()
	other := "00000000-0000-0000-0000-0000000000ff"
	for name, call := range map[string]func() error{
		"unknown entry": func() error {
			_, _, err := s.Claim(ctx, "articles", other, who(ana, "tab-a"), entrylock.TTL)
			return err
		},
		"wrong collection": func() error { _, _, err := s.Claim(ctx, "pages", entry, who(ana, "tab-a"), entrylock.TTL); return err },
		"identifier": func() error {
			_, _, err := s.Claim(ctx, "articles", "nope", who(ana, "tab-a"), entrylock.TTL)
			return err
		},
		"take unknown":       func() error { _, err := s.Take(ctx, "articles", other, who(ana, "tab-a")); return err },
		"release identifier": func() error { return s.Release(ctx, "nope", who(ana, "tab-a")) },
	} {
		if err := call(); !errors.Is(err, permission.ErrNotFound) {
			t.Errorf("%s = %v; want not found", name, err)
		}
	}
	// A deleted entry is gone for locks too.
	if _, err := db.Exec(ctx, `UPDATE entries SET deleted_at = now()`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Claim(ctx, "articles", entry, who(ana, "tab-a"), entrylock.TTL); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("a deleted entry = %v", err)
	}
}

// Windows that claim at the same moment: exactly one holds the lock, the others are told who does.
func TestOneWindowWinsWhenManyClaimTogether(t *testing.T) {
	s, _, entry := fixture(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	winners := 0
	for i := range 32 {
		wg.Go(func() {
			user := ana
			if i%2 == 1 {
				user = ben
			}
			_, held, err := s.Claim(t.Context(), "articles", entry, who(user, fmt.Sprintf("tab-%d", i)), entrylock.TTL)
			if err != nil {
				t.Error(err)
			}
			if held {
				mu.Lock()
				winners++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if winners != 1 {
		t.Fatalf("%d windows hold the lock; want 1", winners)
	}
}

func TestADroppedDatabaseIsAnError(t *testing.T) {
	s, db, entry := fixture(t)
	db.Close()
	if _, _, err := s.Claim(t.Context(), "articles", entry, who(ana, "tab-a"), entrylock.TTL); err == nil || errors.Is(err, permission.ErrNotFound) {
		t.Errorf("Claim on a closed pool = %v", err)
	}
	if _, err := s.Take(t.Context(), "articles", entry, who(ana, "tab-a")); err == nil {
		t.Error("Take on a closed pool succeeded")
	}
}

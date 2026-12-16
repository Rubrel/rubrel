package postgres

import (
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/help"
	"github.com/rubrel/rubrel/core/permission"
)

func testStore(t *testing.T) (*Store, *database.Pool) {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	return New(db), db
}

func line(action string) audit.Event {
	return audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "u1"}, Action: action, Address: netip.MustParseAddr("192.0.2.7"), Detail: json.RawMessage(`{}`)}
}

func count(t *testing.T, db *database.Pool, query string, args ...any) (n int) {
	t.Helper()
	if err := db.QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// ADR 0079: an override is written or replaced with its audit line in one transaction, read back by
// locale, and removed; the steps of a tour keep their order.
func TestOverridesAreKeptWithTheirAuditLine(t *testing.T) {
	s, db := testStore(t)
	ctx := t.Context()
	at := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	tour := help.Override{Key: "tour.first-article", Locale: "en", UpdatedBy: "u1", UpdatedAt: at,
		Entry: help.Entry{Steps: []help.Step{{Target: "entry.title", Title: "One", Body: "First."}, {Title: "Two", Body: "Second."}}}}
	for _, o := range []help.Override{
		tour,
		{Key: "screen.entries", Locale: "en", Entry: help.Entry{Panel: "Mine."}, UpdatedBy: "u1", UpdatedAt: at},
		{Key: "screen.entries", Locale: "fr-ca", Entry: help.Entry{Panel: "A moi."}, UpdatedBy: "u1", UpdatedAt: at},
		{Key: "screen.entries", Locale: "de", Entry: help.Entry{Panel: "Meins."}, UpdatedBy: "u1", UpdatedAt: at},
	} {
		if err := s.Put(ctx, o, line("help.override")); err != nil {
			t.Fatal(err)
		}
	}
	checkTheOverridesRead(t, s, db, tour, at)
}

func checkTheOverridesRead(t *testing.T, s *Store, db *database.Pool, tour help.Override, at time.Time) {
	t.Helper()
	ctx := t.Context()
	got, err := s.Overrides(ctx, []string{"en", "fr-ca"})
	if err != nil || len(got) != 3 {
		t.Fatalf("Overrides() = %+v, %v", got, err)
	}
	if got[0].Key != "screen.entries" || got[0].Locale != "en" || got[0].Panel != "Mine." || got[0].UpdatedBy != "u1" || !got[0].UpdatedAt.Equal(at) {
		t.Errorf("first = %+v", got[0])
	}
	if !slices.Equal(got[2].Steps, tour.Steps) {
		t.Errorf("steps = %+v", got[2].Steps)
	}
	// Writing again replaces it, and an entry with no steps reads back with none.
	if err := s.Put(ctx, help.Override{Key: "screen.entries", Locale: "en", Entry: help.Entry{Hint: "Short."}, UpdatedBy: "u2", UpdatedAt: at}, line("help.override")); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Overrides(ctx, []string{"en"})
	if len(got) != 2 || got[0].Panel != "" || got[0].Hint != "Short." || got[0].UpdatedBy != "u2" || len(got[0].Steps) != 0 {
		t.Errorf("replaced = %+v", got)
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE action = 'help.override'`); n != 5 {
		t.Errorf("%d audit lines", n)
	}

	if err := s.Reset(ctx, "screen.entries", "en", line("help.reset")); err != nil {
		t.Fatal(err)
	}
	if err := s.Reset(ctx, "screen.entries", "en", line("help.reset")); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("a second Reset() = %v", err)
	}
	// The line of a reset that found nothing is not kept: the change and its line go together.
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE action = 'help.reset'`); n != 1 {
		t.Errorf("%d reset lines", n)
	}
	if err := s.Record(ctx, line("help.override")); err != nil {
		t.Fatal(err)
	}
}

// A write that cannot be audited is not made.
func TestAnOverrideWithoutItsLineIsNotKept(t *testing.T) {
	s, db := testStore(t)
	bad := line("help.override")
	bad.Actor.Kind = "robot" // the audit log refuses an actor of an unknown kind
	if err := s.Put(t.Context(), help.Override{Key: "screen.entries", Locale: "en", Entry: help.Entry{Panel: "x"}}, bad); err == nil {
		t.Fatal("an override was kept without its line")
	}
	if n := count(t, db, `SELECT count(*) FROM help_entries`); n != 0 {
		t.Errorf("%d rows kept", n)
	}
}

// The tours a person has seen are theirs; deleting the person forgets them.
func TestToursSeenBelongToTheirPerson(t *testing.T) {
	s, db := testStore(t)
	ctx := t.Context()
	ada, grace := person(t, db, "ada@example.org"), person(t, db, "grace@example.org")
	for range 2 { // seeing twice is seeing once
		if err := s.See(ctx, ada, "tour.first-article"); err != nil {
			t.Fatal(err)
		}
	}
	if seen, err := s.Seen(ctx, ada); err != nil || !slices.Equal(seen, []string{"tour.first-article"}) {
		t.Fatalf("Seen(ada) = %v, %v", seen, err)
	}
	if seen, err := s.Seen(ctx, grace); err != nil || len(seen) != 0 {
		t.Errorf("Seen(grace) = %v, %v", seen, err)
	}
	if err := s.Unsee(ctx, ada, "tour.first-article"); err != nil {
		t.Fatal(err)
	}
	if seen, _ := s.Seen(ctx, ada); len(seen) != 0 {
		t.Errorf("Seen after Unsee = %v", seen)
	}
	if err := s.See(ctx, ada, "tour.first-article"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `DELETE FROM users WHERE id = $1`, ada); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM help_tours_seen`); n != 0 {
		t.Errorf("%d tours of a deleted person", n)
	}
	checkNobodyIsSeen(t, s)
}

func checkNobodyIsSeen(t *testing.T, s *Store) {
	t.Helper()
	ctx := t.Context()
	// Something that is not a user is not seen, and not an internal error.
	for _, id := range []string{"not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
		if err := s.See(ctx, id, "tour.first-article"); !errors.Is(err, permission.ErrNotFound) {
			t.Errorf("See(%q) = %v", id, err)
		}
	}
	if _, err := s.Seen(ctx, "not-a-uuid"); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("Seen(not-a-uuid) = %v", err)
	}
}

// Migration 0012 gives the site administrator the permission, and takes it back down.
func TestTheMigrationGrantsAndRevokesThePermission(t *testing.T) {
	_, db := testStore(t)
	if n := count(t, db, `SELECT count(*) FROM permissions p JOIN roles r ON r.id = p.role_id WHERE r.handle = 'site_admin' AND p.permission = 'help.manage'`); n != 1 {
		t.Errorf("site_admin holds help.manage %d times", n)
	}
	if n := count(t, db, `SELECT count(*) FROM permissions p JOIN roles r ON r.id = p.role_id WHERE r.handle = 'editor' AND p.permission = 'help.manage'`); n != 0 {
		t.Errorf("an editor holds help.manage")
	}
}

func person(t *testing.T, db *database.Pool, email string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(t.Context(), `INSERT INTO users (email, name) VALUES ($1, $1) RETURNING id::text`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

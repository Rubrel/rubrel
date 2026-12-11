package databasetest

import "testing"

// Two tests never see each other's tables, even when their packages run at the same time.
func TestOpenIsolatesSchemas(t *testing.T) {
	a, b := Open(t), Open(t)
	if _, err := a.Exec(t.Context(), `CREATE TABLE only_in_a (id int)`); err != nil {
		t.Fatal(err)
	}
	var visible bool
	if err := b.QueryRow(t.Context(), `SELECT to_regclass('only_in_a') IS NOT NULL`).Scan(&visible); err != nil || visible {
		t.Fatalf("table of one schema visible from another: %v, %v", visible, err)
	}
}

// A test resetting the shared schema (exclusive lock) waits for tests holding their schema.
func TestOpenHoldsTheSharedTestLock(t *testing.T) {
	db := Open(t)
	var free bool
	if err := db.QueryRow(t.Context(), `SELECT pg_try_advisory_lock($1)`, int64(testLock)).Scan(&free); err != nil || free {
		t.Fatalf("exclusive test lock available while a test holds its schema: %v, %v", free, err)
	}
	if err := db.QueryRow(t.Context(), `SELECT pg_try_advisory_lock_shared($1)`, int64(testLock)).Scan(&free); err != nil || !free {
		t.Fatalf("shared test lock refused: %v, %v", free, err)
	}
	if _, err := db.Exec(t.Context(), `SELECT pg_advisory_unlock_shared($1)`, int64(testLock)); err != nil {
		t.Fatal(err)
	}
}

package tus

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Spec: F-MED-01, ADR-0049: abandoned uploads do not stay on disk.

func TestSweepRemovesAbandonedUploadsOnly(t *testing.T) {
	dir := t.TempDir()
	old, fresh, sub := filepath.Join(dir, "old"), filepath.Join(dir, "fresh"), filepath.Join(dir, "sub")
	for _, path := range []string{old, fresh} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-48 * time.Hour)
	for _, path := range []string{old, sub} {
		if err := os.Chtimes(path, past, past); err != nil {
			t.Fatal(err)
		}
	}
	if err := Sweep(dir, time.Now().Add(-24*time.Hour)); err != nil {
		t.Fatalf("Sweep() = %v", err)
	}
	for path, want := range map[string]bool{old: false, fresh: true, sub: true} {
		if _, err := os.Stat(path); (err == nil) != want {
			t.Errorf("%s: kept = %v, want %v", filepath.Base(path), err == nil, want)
		}
	}
	if err := Sweep(filepath.Join(dir, "missing"), time.Now()); err == nil {
		t.Error("Sweep() of a missing directory succeeded")
	}
}

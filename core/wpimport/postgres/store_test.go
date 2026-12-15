package postgres

import (
	"encoding/json"
	"errors"
	"net/netip"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/wpimport"
)

// Spec: F-IMP-01, ADR-0084: runs and the map from the source's items to the entries made are stored; the
// start and the end of a run are written with their audit line or not at all.

func newStore(t *testing.T) (*Store, *database.Pool) {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	return New(db), db
}

func line(action string) audit.Event {
	return audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "u1"}, Action: action, Address: netip.MustParseAddr("192.0.2.7"), Detail: json.RawMessage(`{"a":1}`)}
}

func audited(t *testing.T, db *database.Pool, action string) (n int) {
	t.Helper()
	if err := db.QueryRow(t.Context(), `SELECT count(*) FROM audit_log WHERE action = $1`, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRunsAreStoredWithTheirAuditLines(t *testing.T) {
	s, db := newStore(t)
	ctx := t.Context()
	report := &wpimport.Report{DryRun: false, Phase: "terms", Counts: map[string]*wpimport.Count{"media": {Read: 3}}}
	run, err := s.CreateRun(ctx, wpimport.Run{Kind: "wxr", Site: "old.example.org", StartedBy: "u1", Status: wpimport.Running, Report: report, Options: wpimport.Options{Media: "all"}}, line("imports.start"))
	if err != nil || run.ID == "" || run.Status != wpimport.Running || run.Options.Media != "all" || run.Report.Counts["media"].Read != 3 {
		t.Fatalf("CreateRun() = %+v, %v", run, err)
	}
	var target string
	_ = db.QueryRow(ctx, `SELECT target FROM audit_log WHERE action = 'imports.start'`).Scan(&target)
	if target != run.ID {
		t.Errorf("audit target = %q, want %q", target, run.ID)
	}
	report.Phase = "items"
	if err := s.Progress(ctx, run.ID, report); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Run(ctx, run.ID); err != nil || got.Report.Phase != "items" || got.FinishedAt != nil {
		t.Errorf("Run() = %+v, %v", got, err)
	}
	if err := s.Finish(ctx, run.ID, wpimport.Done, "", report, line("imports.finish")); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Run(ctx, run.ID); got.Status != wpimport.Done || got.FinishedAt == nil || audited(t, db, "imports.finish") != 1 {
		t.Errorf("after Finish() = %+v", got)
	}
	refusedWithoutAudit(t, s, run.ID, report)
	if err := s.Record(ctx, line("imports.start")); err != nil || audited(t, db, "imports.start") != 2 {
		t.Errorf("Record() = %v", err)
	}
	for _, id := range []string{"nope", "00000000-0000-4000-8000-000000000000"} {
		if _, err := s.Run(ctx, id); !errors.Is(err, permission.ErrNotFound) {
			t.Errorf("Run(%q) = %v", id, err)
		}
	}
}

// refusedWithoutAudit: a start or an end that cannot be audited leaves no run and no end.
func refusedWithoutAudit(t *testing.T, s *Store, id string, report *wpimport.Report) {
	t.Helper()
	bad := line("imports.start")
	bad.Actor.Kind = "not-a-kind"
	if _, err := s.CreateRun(t.Context(), wpimport.Run{Kind: "wxr", Site: "x", StartedBy: "u1", Report: report}, bad); err == nil {
		t.Error("a run was made without its audit line")
	}
	if runs, err := s.Runs(t.Context(), 10); err != nil || len(runs) != 1 {
		t.Errorf("Runs() = %d, %v", len(runs), err)
	}
	if err := s.Finish(t.Context(), id, wpimport.Done, "", report, bad); err == nil {
		t.Error("a run ended without its audit line")
	}
}

func TestInterruptEndsRunsLeftRunning(t *testing.T) {
	s, _ := newStore(t)
	ctx := t.Context()
	run, err := s.CreateRun(ctx, wpimport.Run{Kind: "rest", Site: "x", StartedBy: "u1", Status: wpimport.Running, Report: &wpimport.Report{}}, line("imports.start"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Interrupt(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Run(ctx, run.ID); got.Status != wpimport.Interrupted || got.FinishedAt == nil || got.Error == "" {
		t.Errorf("run = %+v", got)
	}
}

func TestMappingsFollowTheSource(t *testing.T) {
	s, _ := newStore(t)
	ctx := t.Context()
	run, _ := s.CreateRun(ctx, wpimport.Run{Kind: "wxr", Site: "x", StartedBy: "u1", Report: &wpimport.Report{}}, line("imports.start"))
	if _, found, err := s.Mapped(ctx, "x", "item", "10"); found || err != nil {
		t.Errorf("Mapped(unknown) = %v, %v", found, err)
	}
	first := wpimport.Mapping{Kind: "item", SourceID: "10", TargetID: "t-1", Collection: "posts", Fingerprint: "f1"}
	if err := s.Map(ctx, "x", run.ID, first); err != nil {
		t.Fatal(err)
	}
	got, found, err := s.Mapped(ctx, "x", "item", "10")
	if err != nil || !found || got != first {
		t.Errorf("Mapped() = %+v, %v, %v", got, found, err)
	}
	// The same source brought again after its entry was deleted points to the new one; another site's is apart.
	again := first
	again.TargetID, again.Fingerprint = "t-2", "f2"
	if err := s.Map(ctx, "x", run.ID, again); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := s.Mapped(ctx, "x", "item", "10"); got != again {
		t.Errorf("after the second Map() = %+v", got)
	}
	if _, found, _ := s.Mapped(ctx, "y", "item", "10"); found {
		t.Error("a mapping crossed sites")
	}
	if _, found, _ := s.Mapped(ctx, "x", "term", "10"); found {
		t.Error("a mapping crossed kinds")
	}
}

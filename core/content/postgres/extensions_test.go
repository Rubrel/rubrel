package postgres

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-EXT-02, ADR 0100: acceptances are kept by module, each change with its audit line.
func TestExtensionsStore(t *testing.T) {
	db := testDB(t)
	store, ctx := NewExtensions(db), t.Context()
	ev := audit.New(ctx, audit.Actor{Kind: audit.User, ID: "u"}, "extensions.accept", "extensions/a")
	if all, err := store.Acceptances(ctx); err != nil || len(all) != 0 {
		t.Fatalf("Acceptances() = %v, %v", all, err)
	}
	if err := store.Withdraw(ctx, "a", ev); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("Withdraw() of nothing = %v", err)
	}
	for _, id := range []string{"a", "b"} {
		if err := store.Accept(ctx, id, json.RawMessage(`{"by": "`+id+`"}`), ev); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Withdraw(ctx, "a", ev); err != nil {
		t.Fatal(err)
	}
	all, err := store.Acceptances(ctx)
	if err != nil || string(all) != `{"b": {"by": "b"}}` {
		t.Errorf("Acceptances() = %s, %v", all, err)
	}
	if err := store.Record(ctx, ev); err != nil {
		t.Fatal(err)
	}
	var lines int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'extensions.accept'`).Scan(&lines); err != nil || lines != 4 {
		t.Errorf("%d audit lines, %v", lines, err)
	}

}

// Without its audit line a change is not kept, and a database that is gone is an error.
func TestExtensionsStoreFailures(t *testing.T) {
	db := testDB(t)
	store, ctx := NewExtensions(db), t.Context()
	ev := audit.New(ctx, audit.Actor{Kind: audit.User, ID: "u"}, "extensions.accept", "extensions/a")
	bad := ev
	bad.Actor.Kind = "robot"
	if err := store.Accept(ctx, "c", json.RawMessage(`{}`), bad); err == nil {
		t.Error("a change was kept without its line")
	}
	if all, _ := store.Acceptances(ctx); all != nil {
		t.Errorf("kept %s", all)
	}
	db.Close()
	if _, err := store.Acceptances(ctx); err == nil {
		t.Error("a closed pool was read")
	}
	if store.Accept(ctx, "c", json.RawMessage(`{}`), ev) == nil || store.Withdraw(ctx, "b", ev) == nil {
		t.Error("a closed pool was written")
	}
}

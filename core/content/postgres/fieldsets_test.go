package postgres

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
)

// Spec: F-CONT-03.

func TestFieldSetsAreStoredAndRemoved(t *testing.T) {
	repo := NewRepository(testDB(t))
	ctx := t.Context()
	event := audit.New(ctx, audit.Actor{Kind: audit.User, ID: "test"}, "fieldset.create", "seo")
	set := content.StoredFieldSet{Handle: "seo", Name: "SEO", Version: 1, Schema: json.RawMessage(`{"type": "object"}`)}
	if err := repo.CreateFieldSet(ctx, set, event); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateFieldSet(ctx, set, event); !errors.Is(err, content.ErrConflict) {
		t.Errorf("twice: %v", err)
	}
	all, err := repo.FieldSets(ctx)
	if err != nil || len(all) != 1 || all[0].Name != "SEO" || all[0].Version != 1 {
		t.Fatalf("FieldSets() = %+v, %v", all, err)
	}
	if err := repo.DeleteFieldSet(ctx, "seo", event); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteFieldSet(ctx, "seo", event); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("gone: %v", err)
	}
}

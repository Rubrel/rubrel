package postgres

import (
	"encoding/json"
	"testing"

	"github.com/rubrel/rubrel/core/content"
)

// Spec: F-CONT-08.

func TestReferrersAreFoundByContainment(t *testing.T) {
	repo := NewRepository(testDB(t))
	ctx := t.Context()
	newCollection(t, repo, "articles")
	one, two := newEntry(t, repo, "articles", "one"), newEntry(t, repo, "articles", "two")
	found, err := repo.EntryCollections(ctx, []string{one.ID, "nonsense"})
	if err != nil || len(found) != 1 || found[one.ID].Collection != "articles" {
		t.Fatalf("EntryCollections() = %+v, %v", found, err)
	}
	within := []content.Containment{{Collection: "articles", Document: json.RawMessage(`{"title": "two"}`)}}
	referrers, total, err := repo.Referrers(ctx, within, one.ID, 1)
	if err != nil || total != 1 || referrers[0].ID != two.ID || referrers[0].Title != "two" {
		t.Fatalf("Referrers() = %+v, %d, %v", referrers, total, err)
	}
	if _, total, err := repo.Referrers(ctx, within, two.ID, 1); err != nil || total != 0 {
		t.Fatalf("an entry is not its own referrer: %d, %v", total, err)
	}
}

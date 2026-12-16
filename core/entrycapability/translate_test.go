package entrycapability_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/content"
)

// Spec: F-I18N-01, F-IA-06, ADR-0091: translating is a capability of a multilingual site only.

func TestTranslatingIsDeclaredOnAMultilingualSite(t *testing.T) {
	f := newFixture(t)
	ctx := f.as(admin())
	made := f.must(ctx, "pages.createDraft", `{"slug": "about", "data": {"title": "About"}}`)
	input := `{"id": "` + made["id"].(string) + `", "locale": "fr"}`
	if _, err := f.invoke(ctx, "pages.createTranslation", input); err == nil {
		t.Fatal("a one-language site translates")
	}
	if _, err := f.service.SaveLocales(t.Context(), json.RawMessage(`{"default": "en", "others": ["fr"]}`)); err != nil {
		t.Fatal(err)
	}
	got := f.must(ctx, "pages.createTranslation", input)
	if got["locale"] != "fr" || got["status"] != "draft" || got["slug"] != "about" {
		t.Fatalf("%v", got)
	}
	if _, err := f.invoke(ctx, "pages.createTranslation", input); !errors.Is(err, content.ErrConflict) {
		t.Fatalf("a second French: %v", err)
	}
}

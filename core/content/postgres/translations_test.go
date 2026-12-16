package postgres

import (
	"encoding/json"
	"testing"

	"github.com/rubrel/rubrel/core/content"
)

// Spec: F-I18N-01, ADR-0091: translation groups and site languages at the repository.

func TestRepositoryStoresLanguagesAndTranslations(t *testing.T) {
	repo := NewRepository(testDB(t))
	ctx := t.Context()
	l, err := repo.Locales(ctx)
	if err != nil || l.Default != "" {
		t.Fatalf("Locales() = %+v, %v", l, err)
	}
	for _, others := range [][]string{{"fr"}, {"fr", "de"}} {
		if err := repo.SaveLocales(ctx, content.Locales{Default: "en", Others: others}, ev()); err != nil {
			t.Fatal(err)
		}
	}
	if l, err = repo.Locales(ctx); err != nil || len(l.Others) != 2 {
		t.Fatalf("Locales() = %+v, %v", l, err)
	}
	createCollectionA(t, repo)
	source := newEntry(t, repo, "a", "one")
	french := source
	french.ID, french.Locale, french.Group = "", "fr", source.ID
	french, err = repo.CreateEntry(ctx, french, ev())
	if err != nil || french.Group != source.ID {
		t.Fatalf("CreateEntry() = %+v, %v", french, err)
	}
	second := french
	second.Slug = "two"
	_, err = repo.CreateEntry(ctx, second, ev())
	wantErr(t, "a second translation in a language", err, content.ErrConflict)

	use, err := repo.LocaleUse(ctx)
	if err != nil || len(use.Entries) != 2 || len(use.Online) != 0 {
		t.Fatalf("LocaleUse() = %+v, %v", use, err)
	}
	all, err := repo.Translations(ctx, []string{source.ID}, false)
	if err != nil || len(all) != 2 || all[0].Locale != "en" || all[1].Locale != "fr" {
		t.Fatalf("Translations() = %+v, %v", all, err)
	}

	// A translation that changed since it was read keeps the whole save out.
	source = all[0]
	source.Data = json.RawMessage(`{"title": "new"}`)
	stale := all[1]
	stale.Revision, stale.Data = 7, source.Data
	_, err = repo.UpdateEntry(ctx, source, content.RevisionUpdate, content.Expect{}, ev(), content.Rewrite{Entry: stale, Event: ev()})
	wantErr(t, "a stale translation", err, content.ErrConflict)
	if stored, err := repo.Entry(ctx, source.ID); err != nil || stored.Revision != 1 {
		t.Fatalf("written anyway: %+v, %v", stored, err)
	}
}

func TestLanguagesOfAStoreThatIsGone(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	if _, err := db.Exec(t.Context(), `INSERT INTO site_settings (key, value) VALUES ('locales', '"garbled"')`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Locales(t.Context()); err == nil {
		t.Error("garbled languages were read")
	}
	db.Close()
	if _, err := repo.Locales(t.Context()); err == nil {
		t.Error("languages of a closed store")
	}
	if err := repo.SaveLocales(t.Context(), content.Locales{Default: "en"}, ev()); err == nil {
		t.Error("saved on a closed store")
	}
}

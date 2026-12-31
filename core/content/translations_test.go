package content_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-I18N-01, F-CONT-05, ADR-0091: the languages of a site, translation groups and shared fields,
// on PostgreSQL.

func (f *flow) languages(document string) error {
	_, err := f.service.SaveLocales(f.t.Context(), json.RawMessage(document))
	return err
}

// shop is a collection whose "price" is the same in every language, with a tree parent and a locked
// block document.
func (f *flow) shop() {
	f.t.Helper()
	schema, err := model.Compile(model.Model{Blueprints: []model.Blueprint{{Key: "default", Fields: []model.Field{
		{Key: "title", Type: model.Text},
		{Key: "price", Type: model.Number, Shared: true},
		{Key: "code", Type: model.Text, Shared: true, MaxLength: new(int)},
		{Key: "parent", Type: model.Reference, To: []string{"shop"}, Shared: true},
	}}}}, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.service.CreateCollection(f.t.Context(), content.Collection{Handle: "shop", Name: "Shop"}, schema); err != nil {
		f.t.Fatal(err)
	}
}

func (f *flow) item(ctx context.Context, id string) content.Entry {
	f.t.Helper()
	return f.must(f.service.Entry(ctx, "shop", id))
}

func (f *flow) save(ctx context.Context, id, data string) (content.Entry, error) {
	return f.service.UpdateEntry(ctx, content.Entry{Collection: "shop", ID: id, Data: json.RawMessage(data)})
}

func TestTheLanguagesOfASite(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	l, err := f.service.Locales(ctx)
	if err != nil || l.Default != "en" || l.Multiple() || !l.Has("en") || l.Has("fr") {
		t.Fatalf("Locales() = %+v, %v; want English only", l, err)
	}
	for _, document := range []string{`{}`, `{"default": "EN"}`, `{"default": "en", "others": ["en"]}`, `{"default": "en", "others": ["fr", "fr"]}`} {
		if err := f.languages(document); !errors.Is(err, content.ErrInvalid) {
			t.Errorf("%s: %v", document, err)
		}
	}
	e := f.create(ctx, "a", "One")
	if err := f.languages(`{"default": "fr"}`); !errors.Is(err, content.ErrConflict) {
		t.Errorf("removing the language of a draft: %v", err)
	}
	// Drafts have no address: the default may change while their language stays.
	if err := f.languages(`{"default": "fr", "others": ["en"]}`); err != nil {
		t.Fatal(err)
	}
	if other := f.create(ctx, "b", "Deux"); other.Locale != "fr" {
		t.Errorf("a new entry is in %q, want the default", other.Locale)
	}
	f.must(f.service.Publish(ctx, "news", e.ID, content.Transition{}))
	if err := f.languages(`{"default": "en", "others": ["fr"]}`); err != nil {
		t.Errorf("the default whose entries are offline: %v", err)
	}
	if err := f.languages(`{"default": "fr", "others": ["en"]}`); !errors.Is(err, content.ErrConflict) {
		t.Errorf("changing the default while its entries are online: %v", err)
	}
	if !slices.Contains(f.audited(), "site.locales") {
		t.Error("no audit line")
	}
}

func TestTranslationsAreDraftCopies(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	source := f.create(ctx, "hello", "Hello")
	translate := func(locale, slug string) (content.Entry, error) {
		return f.service.CreateTranslation(ctx, "news", source.ID, locale, slug)
	}
	if _, err := translate("fr", ""); !errors.Is(err, content.ErrInvalid) {
		t.Fatalf("on a one-language site: %v", err)
	}
	if err := f.languages(`{"default": "en", "others": ["fr", "de"]}`); err != nil {
		t.Fatal(err)
	}
	f.must(f.service.Publish(ctx, "news", source.ID, content.Transition{}))
	f.changes = nil
	french := f.must(translate("fr", ""))
	if french.Locale != "fr" || french.Slug != "hello" || french.Status != content.Draft || french.Group != source.ID ||
		title(french.Data) != "Hello" || french.Publication.PublishedRevision != 0 {
		t.Fatalf("%+v", french)
	}
	if len(f.changes) != 1 || f.changes[0].Group != source.ID || f.changes[0].Action != "entries.create" {
		t.Errorf("changes = %+v", f.changes)
	}
	for _, locale := range []string{"fr", "en"} {
		if _, err := translate(locale, "autre"); !errors.Is(err, content.ErrConflict) {
			t.Errorf("a second %s: %v", locale, err)
		}
	}
	if _, err := translate("es", ""); !errors.Is(err, content.ErrInvalid) {
		t.Errorf("a language the site has not: %v", err)
	}
	translationSlugs(t, f, source, french)
}

// translationSlugs goes on with a third language.
func translationSlugs(t *testing.T, f *flow, source, french content.Entry) {
	t.Helper()
	ctx := t.Context()
	translate := func(locale, slug string) (content.Entry, error) {
		return f.service.CreateTranslation(ctx, "news", source.ID, locale, slug)
	}
	// A taken slug gets a number; a chosen one is refused.
	f.must(f.service.CreateEntry(ctx, content.Entry{Collection: "news", Slug: "hello", Locale: "de", Data: doc("Taken")}))
	if _, err := translate("de", "hello"); !errors.Is(err, content.ErrConflict) {
		t.Errorf("a chosen slug that is taken: %v", err)
	}
	if german := f.must(translate("de", "")); german.Slug != "hello-2" {
		t.Errorf("slug %q", german.Slug)
	}
	all, err := f.service.Translations(ctx, "news", french.ID)
	if err != nil || len(all) != 3 || all[0].Locale != "de" || all[2].Locale != "fr" {
		t.Fatalf("Translations() = %+v, %v", all, err)
	}
	published, err := f.service.PublishedTranslations(ctx, []string{source.ID})
	if err != nil || len(published) != 1 || published[0].ID != source.ID {
		t.Fatalf("PublishedTranslations() = %+v, %v", published, err)
	}
	if _, err := f.service.UpdateEntry(ctx, content.Entry{Collection: "news", ID: french.ID, Locale: "de", Data: french.Data}); !errors.Is(err, content.ErrInvalid) {
		t.Errorf("an entry with translations changed its language: %v", err)
	}
}

func TestSharedFieldsReachEveryWorkingCopy(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	f.shop()
	if err := f.languages(`{"default": "en", "others": ["fr"]}`); err != nil {
		t.Fatal(err)
	}
	source := f.must(f.service.CreateEntry(ctx, content.Entry{Collection: "shop", Slug: "cup", Data: json.RawMessage(`{"title": "Cup", "price": 3}`)}))
	if shared, err := f.service.SharedFields(ctx, source); err != nil || len(shared) != 0 {
		t.Errorf("without a translation, %v is shared, %v", shared, err)
	}
	french := f.must(f.service.CreateTranslation(ctx, "shop", source.ID, "fr", "tasse"))
	if shared, err := f.service.SharedFields(ctx, french); err != nil || !slices.Contains(shared, "price") || slices.Contains(shared, "title") {
		t.Errorf("%v is shared, %v", shared, err)
	}
	f.must(f.save(ctx, french.ID, `{"title": "Tasse", "price": 3}`))
	f.must(f.service.Publish(ctx, "shop", french.ID, content.Transition{}))
	f.changes = nil

	// A translatable field stays where it was written.
	f.must(f.save(ctx, source.ID, `{"title": "Mug", "price": 3}`))
	if got := f.item(ctx, french.ID); title(got.Data) != "Tasse" || len(f.changes) != 1 {
		t.Fatalf("%s, %+v", got.Data, f.changes)
	}
	f.changes = nil
	f.must(f.save(ctx, source.ID, `{"title": "Mug", "price": 5}`))
	got := f.item(ctx, french.ID)
	if title(got.Data) != "Tasse" || string(got.Data) != `{"price": 5, "title": "Tasse"}` {
		t.Errorf("working copy %s", got.Data)
	}
	online, err := f.service.PublishedTranslations(ctx, []string{source.ID})
	if err != nil || len(online) != 1 || string(online[0].Data) != `{"price": 3, "title": "Tasse"}` {
		t.Errorf("published copy %+v, %v", online, err)
	}
	if len(f.changes) != 2 || f.changes[0].EntryID != french.ID {
		t.Errorf("a change per entry written: %+v", f.changes)
	}
	// A value taken away goes away everywhere.
	f.must(f.save(ctx, source.ID, `{"title": "Mug"}`))
	if got := f.item(ctx, french.ID); string(got.Data) != `{"title": "Tasse"}` {
		t.Errorf("%s", got.Data)
	}
}

// Spec: ADR-0103: a translation is behind its source once the source's own text changed after it.
func TestATranslationBehindItsSourceIsMarked(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	f.shop()
	if err := f.languages(`{"default": "en", "others": ["fr"]}`); err != nil {
		t.Fatal(err)
	}
	source := f.must(f.service.CreateEntry(ctx, content.Entry{Collection: "shop", Slug: "cup", Data: json.RawMessage(`{"title": "Cup", "price": 3}`)}))
	french := f.must(f.service.CreateTranslation(ctx, "shop", source.ID, "fr", "tasse"))
	for _, step := range []struct {
		name, id, data string
		want           bool
	}{
		{"the translation is written", french.ID, `{"title": "Tasse", "price": 3}`, false},
		{"only a shared value of the source changes", source.ID, `{"title": "Cup", "price": 4}`, false},
		{"only the related entries of the source change", source.ID, `{"title": "Cup", "price": 4, "_related": {"pinned": ["` + french.ID + `"]}}`, false},
		{"the source is saved as it was", source.ID, `{"title": "Cup", "price": 4, "_related": {"pinned": ["` + french.ID + `"]}}`, false},
		// The copy of the price writes the translation in the same save, and must not hide the new title.
		{"text and a shared value of the source change", source.ID, `{"title": "Mug", "price": 5}`, true},
		{"only a shared value of the translation changes", french.ID, `{"title": "Tasse", "price": 6}`, true},
		{"the translation follows", french.ID, `{"title": "Chope", "price": 6}`, false},
		{"text is taken away from the source", source.ID, `{"price": 6}`, true},
	} {
		f.must(f.save(ctx, step.id, step.data))
		if got := f.item(ctx, french.ID); got.Outdated != step.want {
			t.Errorf("%s: outdated = %v, want %v", step.name, got.Outdated, step.want)
		}
		if f.item(ctx, source.ID).Outdated {
			t.Errorf("%s: the source is marked", step.name)
		}
	}

	// The keys of a nested value come back from the store in another order and spacing: not a new text.
	const document = `{"title":"Cup","price":%s,"seo":{"noindex":false,"description":"A cup","title":"Cup"}}`
	f.must(f.save(ctx, source.ID, fmt.Sprintf(document, "7")))
	f.must(f.save(ctx, french.ID, `{"title": "Tasse", "price": 7}`))
	f.must(f.save(ctx, source.ID, fmt.Sprintf(document, "7")))
	f.must(f.save(ctx, source.ID, fmt.Sprintf(document, "8")))
	if f.item(ctx, french.ID).Outdated {
		t.Error("a nested value saved as it was marks the translation")
	}

	// Nor is the mark of what AI wrote, which a person takes off once they rewrote it (ADR 0099).
	marked, err := content.WithAIMark(json.RawMessage(`{"title": "Bowl", "price": 8}`), content.AIMark{On: "title", At: time.Now(), Model: "m", Suggestion: "s"})
	if err != nil {
		t.Fatal(err)
	}
	f.must(f.service.UpdateEntry(ctx, content.Entry{Collection: "shop", ID: source.ID, Data: marked, Suggestion: "s"}))
	f.must(f.save(ctx, french.ID, `{"title": "Bol", "price": 8}`))
	f.must(f.save(ctx, source.ID, `{"title": "Bowl", "price": 8, "_ai": {"marks": []}}`))
	if f.item(ctx, french.ID).Outdated || len(content.AIMarksOf(f.item(ctx, source.ID).Data)) != 0 {
		t.Error("taking a mark off marks the translation, or keeps the mark")
	}

	// The public learns nothing of what is being written.
	f.must(f.service.Publish(ctx, "shop", french.ID, content.Transition{}))
	online, err := f.service.PublishedTranslations(ctx, []string{source.ID})
	if err != nil || len(online) != 1 || online[0].Outdated {
		t.Errorf("published copy %+v, %v", online, err)
	}
	if err := f.service.DeleteEntry(ctx, "shop", source.ID); err != nil {
		t.Fatal(err)
	}
	if f.item(ctx, french.ID).Outdated {
		t.Error("marked behind a source that is gone")
	}
}

func TestASharedSaveIsAllOrNothing(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	f.shop()
	if err := f.languages(`{"default": "en", "others": ["fr"]}`); err != nil {
		t.Fatal(err)
	}
	mine := f.person("00000000-0000-0000-0000-000000000001", permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: "shop", Action: capability.Create}, Scope: permission.All},
		permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: "shop", Action: capability.Read}, Scope: permission.All},
		permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: "shop", Action: capability.Update}, Scope: permission.Own})
	source := f.must(f.service.CreateEntry(mine, content.Entry{Collection: "shop", Slug: "cup", Data: json.RawMessage(`{"price": 3}`)}))
	theirs := f.must(f.service.CreateTranslation(ctx, "shop", source.ID, "fr", ""))

	refused := func(name string, err error, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
		for _, id := range []string{source.ID, theirs.ID} {
			if got := f.item(ctx, id); string(got.Data) != `{"price": 3}` {
				t.Errorf("%s: written anyway: %s", name, got.Data)
			}
		}
	}
	_, err := f.save(mine, source.ID, `{"price": 4}`)
	refused("someone else's translation", err, content.ErrForbidden)

	f.must(f.service.Submit(ctx, "shop", theirs.ID, content.Transition{}))
	_, err = f.service.UpdateEntryIf(ctx, content.Entry{Collection: "shop", ID: source.ID, Data: json.RawMessage(`{"price": 4}`)}, content.Expect{Status: content.Draft})
	refused("a translation that is not a draft, for AI", err, content.ErrConflict)

	_, err = f.save(ctx, source.ID, `{"price": 3, "code": "x"}`)
	refused("a value that does not validate", err, content.ErrInvalid)

	if _, err := f.db.Exec(ctx, `UPDATE entries SET data = '{"price": 3, "title": 5}' WHERE id = $1`, theirs.ID); err != nil {
		t.Fatal(err)
	}
	_, err = f.save(ctx, source.ID, `{"price": 4}`)
	if !errors.Is(err, content.ErrInvalid) || !strings.Contains(err.Error(), `the "fr" translation`) {
		t.Errorf("a translation that would not validate: %v", err)
	}
	if got := f.item(ctx, source.ID); string(got.Data) != `{"price": 3}` {
		t.Errorf("written anyway: %s", got.Data)
	}
}

func (f *flow) person(id string, grants ...permission.Grant) context.Context {
	return user(f.t.Context(), id, permission.Compile(permission.Role{Handle: "r", Name: "R", Grants: grants}))
}

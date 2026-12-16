package content_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-I18N-01, ADR-0091: a store that fails is never read as "one language" or "no translation".

var errDown = errors.New("database down")

// flaky fails one method of the repository, after it has answered the first calls.
type flaky struct {
	content.Repository
	method string
	after  *int
}

func (f flaky) down(method string) bool {
	if f.method != method {
		return false
	}
	*f.after--
	return *f.after < 0
}

func (f flaky) Locales(ctx context.Context) (content.Locales, error) {
	if f.down("Locales") {
		return content.Locales{}, errDown
	}
	return f.Repository.Locales(ctx)
}

func (f flaky) LocaleUse(ctx context.Context) (content.LocaleUse, error) {
	if f.down("LocaleUse") {
		return content.LocaleUse{}, errDown
	}
	return f.Repository.LocaleUse(ctx)
}

func (f flaky) SaveLocales(ctx context.Context, l content.Locales, ev audit.Event) error {
	if f.down("SaveLocales") {
		return errDown
	}
	return f.Repository.SaveLocales(ctx, l, ev)
}

func (f flaky) Translations(ctx context.Context, groups []string, published bool) ([]content.Entry, error) {
	if f.down("Translations") {
		return nil, errDown
	}
	return f.Repository.Translations(ctx, groups, published)
}

func (f flaky) Collection(ctx context.Context, handle string) (content.Collection, error) {
	if f.down("Collection") {
		return content.Collection{}, errDown
	}
	return f.Repository.Collection(ctx, handle)
}

func (f flaky) SchemaRevision(ctx context.Context, collection string, version int) (content.SchemaRevision, error) {
	if f.down("SchemaRevision") {
		return content.SchemaRevision{}, errDown
	}
	return f.Repository.SchemaRevision(ctx, collection, version)
}

func TestStoreFailuresReachTheCaller(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	f.shop()
	if err := f.languages(`{"default": "en", "others": ["fr", "de"]}`); err != nil {
		t.Fatal(err)
	}
	source := f.must(f.service.CreateEntry(ctx, content.Entry{Collection: "shop", Slug: "cup", Data: json.RawMessage(`{"price": 3}`)}))
	f.must(f.service.CreateTranslation(ctx, "shop", source.ID, "fr", ""))
	down := func(method string, after int) *content.Service {
		return content.NewService(flaky{Repository: postgres.NewRepository(f.db), method: method, after: &after})
	}
	failed := func(what string, err error) {
		t.Helper()
		if !errors.Is(err, errDown) {
			t.Errorf("%s: %v", what, err)
		}
	}
	_, err := down("Locales", 0).Locales(ctx)
	failed("locales", err)
	_, err = down("Locales", 0).CreateEntry(ctx, content.Entry{Collection: "shop", Slug: "a", Data: json.RawMessage(`{}`)})
	failed("an entry without a language", err)
	for _, method := range []string{"Locales", "LocaleUse", "SaveLocales"} {
		_, err = down(method, 0).SaveLocales(ctx, json.RawMessage(`{"default": "en", "others": ["fr", "de"]}`))
		failed("save with "+method, err)
	}
	for _, method := range []string{"Locales", "Translations", "Collection"} {
		_, err = down(method, 0).CreateTranslation(ctx, "shop", source.ID, "de", "")
		failed("translate with "+method, err)
	}
	for _, after := range []int{1, 2} {
		_, err = down("Collection", after).CreateTranslation(ctx, "shop", source.ID, "de", "")
		failed("translate with Collection", err)
	}
	for _, method := range []string{"Translations", "Collection"} {
		_, err = down(method, 0).Translations(ctx, "shop", source.ID)
		failed("list with "+method, err)
	}
	_, err = down("Translations", 0).PublishedTranslations(ctx, []string{source.ID})
	failed("published translations", err)
	if got, err := down("Translations", 0).PublishedTranslations(ctx, nil); err != nil || got != nil {
		t.Errorf("no group: %v, %v", got, err)
	}
	save := func(s *content.Service) error {
		_, err := s.UpdateEntry(ctx, content.Entry{Collection: "shop", ID: source.ID, Data: json.RawMessage(`{"price": 4}`)})
		return err
	}
	failed("save with Translations", save(down("Translations", 0)))
	for after := range 4 {
		failed("save with Collection", save(down("Collection", after)))
	}
	failed("save with SchemaRevision", save(down("SchemaRevision", 0)))
	if got := f.item(ctx, source.ID); string(got.Data) != `{"price": 3}` {
		t.Errorf("written anyway: %s", got.Data)
	}
}

func TestAMenuIsTranslatedLikeAnEntry(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	if err := f.languages(`{"default": "en", "others": ["fr"]}`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.CreateCollection(ctx, content.Collection{Handle: "header", Name: "Header", Kind: content.KindMenu}, nil); err != nil {
		t.Fatal(err)
	}
	english := f.must(f.service.CreateEntry(ctx, content.Entry{Collection: "header", Data: json.RawMessage(`{"items": []}`)}))
	french := f.must(f.service.CreateTranslation(ctx, "header", english.ID, "fr", "ignored"))
	if french.Slug != "header" || french.Locale != "fr" {
		t.Errorf("%+v", french)
	}
	all, err := f.service.Translations(ctx, "header", english.ID)
	if err != nil || len(all) != 2 {
		t.Errorf("Translations() = %+v, %v", all, err)
	}
	if _, err := f.service.CreateTranslation(ctx, "header", french.ID, "en", ""); !errors.Is(err, content.ErrConflict) {
		t.Errorf("a second English menu: %v", err)
	}
}

func TestATranslationThatCannotBeMade(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	if err := f.languages(`{"default": "en", "others": ["fr"]}`); err != nil {
		t.Fatal(err)
	}
	source := f.create(ctx, "a", "One")
	const missing = "00000000-0000-0000-0000-000000000000"
	_, err := f.service.CreateTranslation(ctx, "news", missing, "fr", "")
	if !errors.Is(err, content.ErrNotFound) {
		t.Errorf("of nothing: %v", err)
	}
	if _, err := f.service.Translations(ctx, "news", missing); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("of nothing: %v", err)
	}
	if _, err := f.service.CreateTranslation(ctx, "news", source.ID, "fr", "Not a slug"); !errors.Is(err, content.ErrInvalid) {
		t.Errorf("a bad slug: %v", err)
	}
	reader := f.person("00000000-0000-0000-0000-000000000002",
		permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: "news", Action: capability.Read}, Scope: permission.All})
	if _, err := f.service.CreateTranslation(reader, "news", source.ID, "fr", ""); !errors.Is(err, content.ErrForbidden) {
		t.Errorf("without the permission: %v", err)
	}
	if _, err := f.db.Exec(ctx, `UPDATE entries SET data = '{}' WHERE id = $1`, source.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.CreateTranslation(ctx, "news", source.ID, "fr", ""); !errors.Is(err, content.ErrInvalid) {
		t.Errorf("a source that no longer validates: %v", err)
	}
	if got := (content.Locales{}).OrSingle(); got.Default != "en" {
		t.Errorf("%+v", got)
	}
	if got := (content.Locales{Default: "fr"}).OrSingle(); got.Others == nil {
		t.Errorf("%+v", got)
	}
}

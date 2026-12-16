package help

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/permission"
)

// F-AIDE-01, ADR 0079: a field's hint is the schema's, and a module may declare more on top.
func TestTheSchemaAndTheModulesFeedTheCatalog(t *testing.T) {
	s, _ := newService(t)
	if err := s.Registry.Declare("articles-module", "en", map[string]Entry{FieldKey("articles", "seo.title"): {Tooltip: "Keep it short."}}); err != nil {
		t.Fatal(err)
	}
	catalog, err := s.Catalog(t.Context(), session(t), "en")
	if err != nil {
		t.Fatal(err)
	}
	title, seoTitle := catalog.Entries[FieldKey("articles", "title")], catalog.Entries[FieldKey("articles", "seo.title")]
	if title.Hint != "What readers see first." || seoTitle.Hint != "Shown in search results." || seoTitle.Tooltip != "Keep it short." {
		t.Fatalf("schema and module: %+v, %+v", title, seoTitle)
	}
	if _, empty := catalog.Entries[FieldKey("articles", "seo")]; empty || catalog.Entries[ScreenKey("entries")].Panel == "" {
		t.Errorf("a key that says nothing is served, or one that says something is not: %v", catalog.Entries)
	}
}

// F-AIDE-02, ADR 0079: the site's text wins, level by level and locale by locale.
func TestTheSiteOverridesWhatIsShipped(t *testing.T) {
	s, _ := newService(t)
	ctx, admin := t.Context(), session(t, "help.manage")
	for key, in := range map[string]Entry{
		FieldKey("articles", "title"): {Hint: "  The headline.  "},
		ScreenKey("entries"):          {Panel: "Our own words."},
	} {
		if err := s.Override(ctx, admin, key, "en", in); err != nil {
			t.Fatal(err)
		}
	}
	catalog, _ := s.Catalog(ctx, session(t), "en")
	if got := catalog.Entries[FieldKey("articles", "title")]; got.Hint != "The headline." {
		t.Errorf("the override did not win: %+v", got)
	}
	if got := catalog.Entries[ScreenKey("entries")]; got.Panel != "Our own words." {
		t.Errorf("screen = %+v", got)
	}
	fr, _ := s.Catalog(ctx, session(t), "fr")
	if got := fr.Entries[FieldKey("articles", "title")]; got.Hint != "What readers see first." || fr.Locale != "fr" {
		t.Errorf("a locale got another's override: %+v", got)
	}
	if err := s.Override(ctx, admin, ScreenKey("entries"), "fr", Entry{Panel: "Nos mots."}); err != nil {
		t.Fatal(err)
	}
	frCA, _ := s.Catalog(ctx, session(t), "FR-ca")
	if frCA.Entries[ScreenKey("entries")].Panel != "Nos mots." || frCA.Locale != "fr-ca" {
		t.Errorf("a regional locale does not read its language's override: %+v", frCA.Entries[ScreenKey("entries")])
	}
}

// ADR 0079: resetting gives the shipped text back, and every change leaves an audit line without the text.
func TestResettingGivesTheShippedTextBack(t *testing.T) {
	s, store := newService(t)
	ctx, admin := t.Context(), session(t, "help.manage")
	key := FieldKey("articles", "title")
	if err := s.Override(ctx, admin, key, "en", Entry{Hint: "Our own words."}); err != nil {
		t.Fatal(err)
	}
	if err := s.Reset(ctx, admin, key, "en"); err != nil {
		t.Fatal(err)
	}
	catalog, _ := s.Catalog(ctx, session(t), "en")
	if catalog.Entries[key].Hint != "What readers see first." {
		t.Error("reset did not give the schema's help back")
	}
	if err := s.Reset(ctx, admin, key, "en"); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("a second Reset() = %v", err)
	}
	if want := []string{"help.override", "help.reset"}; !slices.Equal(store.actions(), want) {
		t.Errorf("audit lines %v, want %v", store.actions(), want)
	}
	for _, line := range store.lines {
		if strings.Contains(string(line.Detail), "own words") || line.Target == "" {
			t.Errorf("an audit line holds the text, or no key: %+v %s", line, line.Detail)
		}
	}
}

func TestAnOverrideIsChecked(t *testing.T) {
	s, store := newService(t)
	ctx, admin := t.Context(), session(t, "help.manage")
	step := []Step{{Title: "T", Body: "B"}}
	for name, c := range map[string]struct {
		key, locale string
		entry       Entry
		want        error
	}{
		"a key nobody has":      {FieldKey("articles", "nothing"), "en", Entry{Hint: "x"}, ErrUnknownKey},
		"a collection it hides": {FieldKey("pages", "title"), "en", Entry{Hint: "x"}, permission.ErrNotFound},
		"nothing written":       {ScreenKey("entries"), "en", Entry{Hint: "  "}, permission.ErrInvalid},
		"steps on a screen":     {ScreenKey("entries"), "en", Entry{Steps: step}, permission.ErrInvalid},
		"a panel on a tour":     {TourKey("first-article"), "en", Entry{Panel: "x"}, permission.ErrInvalid},
		"markup":                {ScreenKey("entries"), "en", Entry{Panel: "<b>x</b>"}, permission.ErrInvalid},
		"a bad locale":          {ScreenKey("entries"), "??", Entry{Panel: "x"}, permission.ErrInvalid},
	} {
		if err := s.Override(ctx, admin, c.key, c.locale, c.entry); !errors.Is(err, c.want) {
			t.Errorf("%s: Override() = %v", name, err)
		}
	}
	if err := s.Override(ctx, admin, TourKey("first-article"), "en", Entry{Steps: step}); err != nil {
		t.Errorf("Override(tour) = %v", err)
	}
	if err := s.Reset(ctx, admin, ScreenKey("entries"), "??"); !errors.Is(err, permission.ErrInvalid) {
		t.Errorf("Reset(??) = %v", err)
	}
	if len(store.lines) != 1 {
		t.Errorf("refused overrides left %d lines", len(store.lines))
	}
}

func TestOnlyWhoManagesTheHelpOverridesIt(t *testing.T) {
	s, store := newService(t)
	ctx, editor := t.Context(), session(t, "entries:articles.read")
	if err := s.Override(ctx, editor, ScreenKey("entries"), "en", Entry{Panel: "x"}); !errors.Is(err, permission.ErrForbidden) {
		t.Errorf("Override() = %v", err)
	}
	if err := s.Reset(ctx, editor, ScreenKey("entries"), "en"); !errors.Is(err, permission.ErrForbidden) {
		t.Errorf("Reset() = %v", err)
	}
	if _, err := s.Rows(ctx, editor, "en"); !errors.Is(err, permission.ErrForbidden) {
		t.Errorf("Rows() = %v", err)
	}
	if want := []string{"help.override", "help.reset", "help.list"}; !slices.Equal(store.actions(), want) || !strings.Contains(string(store.lines[0].Detail), "refused") {
		t.Errorf("refusals are not recorded: %v", store.actions())
	}
	// Reading the help takes no permission, and a refusal that cannot be recorded is not hidden.
	if _, err := s.Catalog(ctx, editor, "en"); err != nil {
		t.Errorf("Catalog() = %v", err)
	}
	store.failWith = errBroken
	if err := s.Override(ctx, editor, ScreenKey("entries"), "en", Entry{Panel: "x"}); !errors.Is(err, permission.ErrForbidden) || !errors.Is(err, errBroken) {
		t.Errorf("a lost refusal = %v", err)
	}
}

// The screen where the help is edited lists every key with what is shipped, what the site wrote and
// what is served, and keeps what no longer belongs to a key so that it can be reset.
func TestTheRowsOfTheHelpScreen(t *testing.T) {
	s, store := newService(t)
	ctx, admin := t.Context(), session(t, "help.manage")
	if err := s.Override(ctx, admin, FieldKey("articles", "title"), "en", Entry{Tooltip: "Mind the length."}); err != nil {
		t.Fatal(err)
	}
	store.rows[[2]string{FieldKey("gone", "title"), "en"}] = Override{Key: FieldKey("gone", "title"), Locale: "en", Entry: Entry{Hint: "Old."}}
	rows, err := s.Rows(ctx, admin, "en")
	if err != nil || !slices.IsSortedFunc(rows, func(a, b Row) int { return strings.Compare(a.Key, b.Key) }) {
		t.Fatalf("Rows() = %v, %v", rows, err)
	}
	by := map[string]Row{}
	for _, r := range rows {
		by[r.Key] = r
	}
	title := by[FieldKey("articles", "title")]
	if title.Source != "schema" || title.Kind != KindField || title.Shipped.Hint != "What readers see first." || title.Site.Tooltip != "Mind the length." ||
		title.Effective.Hint == "" || title.Effective.Tooltip == "" || title.Orphan {
		t.Errorf("the title row = %+v", title)
	}
	if got := by[CollectionKey("articles")]; got.Source != "schema" || !got.Effective.Empty() {
		t.Errorf("the collection row = %+v", got)
	}
	if got := by[ScreenKey("entries")]; got.Source != CoreModule || got.Shipped.Panel == "" {
		t.Errorf("the screen row = %+v", got)
	}
	if got := by[FieldKey("gone", "title")]; !got.Orphan || got.Source != "site" || got.Effective.Hint != "Old." {
		t.Errorf("the orphan row = %+v", got)
	}
	if _, err := s.Rows(ctx, admin, "??"); !errors.Is(err, permission.ErrInvalid) {
		t.Errorf("Rows(??) = %v", err)
	}
}

func TestTheStoreAndTheSchemaFailing(t *testing.T) {
	s, store := newService(t)
	ctx, admin := t.Context(), session(t, "help.manage")
	store.failWith = errBroken
	if _, err := s.Catalog(ctx, admin, "en"); !errors.Is(err, errBroken) {
		t.Errorf("Catalog() = %v", err)
	}
	if _, err := s.Rows(ctx, admin, "en"); !errors.Is(err, errBroken) {
		t.Errorf("Rows() = %v", err)
	}
	store.failWith = nil
	s.Schema = fixedSchema{err: errBroken}
	if _, err := s.Catalog(ctx, admin, "en"); !errors.Is(err, errBroken) {
		t.Errorf("Catalog(schema down) = %v", err)
	}
	if _, err := s.Catalog(ctx, admin, "??"); !errors.Is(err, permission.ErrInvalid) {
		t.Errorf("Catalog(??) = %v", err)
	}
	s.Schema = nil
	if err := s.Override(ctx, admin, ScreenKey("entries"), "en", Entry{Panel: "x"}); err != nil {
		t.Errorf("Override() without a schema = %v", err)
	}
	if err := s.Override(ctx, admin, FieldKey("articles", "title"), "en", Entry{Hint: "x"}); !errors.Is(err, ErrUnknownKey) {
		t.Errorf("a field without a schema = %v", err)
	}
}

// F-AIDE-01: a tour is offered once per person; finishing or dismissing it is remembered, and the
// person can have it again.
func TestATourIsRememberedPerPerson(t *testing.T) {
	s, store := newService(t)
	ctx, ada, grace := t.Context(), sessionOf(t, "ada"), sessionOf(t, "grace")
	if got, err := s.Catalog(ctx, ada, "en"); err != nil || len(got.Seen) != 0 || got.Seen == nil {
		t.Fatalf("a new person has seen %v, %v", got.Seen, err)
	}
	if err := s.Finish(ctx, ada, "first-article"); err != nil {
		t.Fatal(err)
	}
	if err := s.Finish(ctx, ada, "first-article"); err != nil {
		t.Errorf("finishing twice = %v", err)
	}
	if got, _ := s.Catalog(ctx, ada, "en"); !slices.Equal(got.Seen, []string{TourKey("first-article")}) {
		t.Errorf("seen = %v", got.Seen)
	}
	if got, _ := s.Catalog(ctx, grace, "en"); len(got.Seen) != 0 {
		t.Errorf("another person has seen %v", got.Seen)
	}
	if err := s.Restart(ctx, ada, "first-article"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Catalog(ctx, ada, "en"); len(got.Seen) != 0 {
		t.Errorf("seen after restart = %v", got.Seen)
	}
	for _, name := range []string{"nothing", "../x", "has space"} {
		if err := s.Finish(ctx, ada, name); !errors.Is(err, ErrUnknownKey) {
			t.Errorf("Finish(%q) = %v", name, err)
		}
		if err := s.Restart(ctx, ada, name); !errors.Is(err, ErrUnknownKey) {
			t.Errorf("Restart(%q) = %v", name, err)
		}
	}
	if len(store.lines) != 0 {
		t.Error("a person's own tours are audited")
	}
}

func TestTheClockStampsAnOverride(t *testing.T) {
	s, store := newService(t)
	at := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return at }
	if err := s.Override(t.Context(), session(t, "help.manage"), ScreenKey("entries"), "en", Entry{Panel: "x"}); err != nil {
		t.Fatal(err)
	}
	if got := store.rows[[2]string{ScreenKey("entries"), "en"}]; !got.UpdatedAt.Equal(at) || got.UpdatedBy != "user-1" {
		t.Errorf("override = %+v", got)
	}
	// The key is checked against what the schema says too: its failing is the caller's.
	s.Schema = fixedSchema{err: errBroken}
	if err := s.Override(t.Context(), session(t, "help.manage"), ScreenKey("entries"), "en", Entry{Panel: "x"}); !errors.Is(err, errBroken) {
		t.Errorf("Override(schema down) = %v", err)
	}
	if _, err := s.Rows(t.Context(), session(t, "help.manage"), "en"); !errors.Is(err, errBroken) {
		t.Errorf("Rows(schema down) = %v", err)
	}
}

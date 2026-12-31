package help

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rubrel/rubrel/core/permission"
)

// F-AIDE-02: modules declare their help with the registry the core uses itself; a locale falls back to
// its language, then to English.
func TestAModuleDeclaresItsHelp(t *testing.T) {
	r := NewCoreRegistry()
	if err := r.Declare("forms", "en", map[string]Entry{
		ScreenKey("forms"):      {Panel: "Your forms."},
		ActionKey("forms.send"): {Tooltip: "Sends the form."},
	}); err != nil {
		t.Fatal(err)
	}
	if err := r.Declare("forms", "fr-ca", map[string]Entry{ScreenKey("forms"): {Panel: "Vos formulaires."}}); err != nil {
		t.Fatal(err)
	}
	for locale, want := range map[string]string{"en": "Your forms.", "fr-ca": "Vos formulaires.", "fr": "Your forms.", "de": "Your forms."} {
		if e, module, ok := r.Declared(locale, ScreenKey("forms")); !ok || e.Panel != want || module != "forms" {
			t.Errorf("Declared(%s) = %+v, %s, %v", locale, e, module, ok)
		}
	}
	if _, _, ok := r.Declared("en", ScreenKey("nothing")); ok {
		t.Error("a key nobody declared was found")
	}
	if r.Module(ScreenKey("forms")) != "forms" || r.Module(ScreenKey("entries")) != CoreModule || r.Module("screen.none") != "" {
		t.Error("Module()")
	}
	if keys := r.Keys(); !slices.IsSorted(keys) || !slices.Contains(keys, ActionKey("forms.send")) || !slices.Contains(keys, TourKey("first-article")) {
		t.Errorf("Keys() = %v", keys)
	}
}

func TestADeclarationIsRefusedWhole(t *testing.T) {
	r := NewCoreRegistry()
	before := len(r.Keys())
	for name, c := range map[string]struct {
		module, locale string
		entries        map[string]Entry
		want           error
	}{
		"another module's key": {"forms", "en", map[string]Entry{ScreenKey("forms"): {Panel: "ok"}, ScreenKey("entries"): {Panel: "mine"}}, ErrDuplicate},
		"a key out of grammar": {"forms", "en", map[string]Entry{"forms": {Panel: "x"}}, permission.ErrInvalid},
		"a bad entry":          {"forms", "en", map[string]Entry{ScreenKey("forms"): {Panel: "<b>"}}, permission.ErrInvalid},
		"an empty entry":       {"forms", "en", map[string]Entry{ScreenKey("forms"): {}}, permission.ErrInvalid},
		"a bad locale":         {"forms", "klingon!", map[string]Entry{ScreenKey("forms"): {Panel: "x"}}, permission.ErrInvalid},
		"no module":            {"", "en", map[string]Entry{ScreenKey("forms"): {Panel: "x"}}, permission.ErrInvalid},
	} {
		if err := r.Declare(c.module, c.locale, c.entries); !errors.Is(err, c.want) {
			t.Errorf("%s: Declare() = %v", name, err)
		}
	}
	if len(r.Keys()) != before {
		t.Error("a refused declaration left some of its keys")
	}
}

// The help the product ships is valid, English, and covers every screen of the admin.
func TestTheShippedHelp(t *testing.T) {
	r := NewCoreRegistry()
	for _, screen := range []string{"home", "collections", "newCollection", "entries", "entry", "fields", "menus", "globals",
		"fieldSets", "media", "settings.general", "settings.redirects", "settings.ai", "settings.providers", "settings.traffic", "users", "roles", "audit", "webhooks", "profile", "help"} {
		if e, _, ok := r.Declared(DefaultLocale, ScreenKey(screen)); !ok || e.Panel == "" {
			t.Errorf("screen %s has no panel", screen)
		}
	}
	tour, _, ok := r.Declared(DefaultLocale, TourKey("first-article"))
	if !ok || len(tour.Steps) < 3 {
		t.Fatalf("the first tour = %+v", tour)
	}
	for _, key := range r.Keys() {
		if e, _, _ := r.Declared(DefaultLocale, key); strings.HasPrefix(key, KindTour+".") != (len(e.Steps) > 0) {
			t.Errorf("%s: only tours have steps, and tours only steps", key)
		}
	}
}

// Spec: F-I18N-01, ADR-0103: the shipped help is translated whole, level by level.
func TestTheShippedHelpIsInFrench(t *testing.T) {
	r := NewCoreRegistry()
	for _, key := range r.Keys() {
		english, french := r.entries[DefaultLocale][key].entry, r.entries["fr"][key].entry
		same := (english.Hint == "") == (french.Hint == "") && (english.Tooltip == "") == (french.Tooltip == "") &&
			(english.Panel == "") == (french.Panel == "") && len(english.Steps) == len(french.Steps)
		if !same {
			t.Fatalf("%s: catalog/fr.json does not have the levels of catalog/en.json: %+v", key, french)
		}
		for i, step := range french.Steps {
			if step.Target != english.Steps[i].Target {
				t.Errorf("%s: step %d points to %s, not %s", key, i+1, step.Target, english.Steps[i].Target)
			}
		}
	}
}

type brokenDeclarer struct{}

func (brokenDeclarer) Declare(string, string, map[string]Entry) error { return errBroken }

func TestTheShippedHelpStopsAtTheFirstRefusal(t *testing.T) {
	if err := DeclareCore(brokenDeclarer{}); !errors.Is(err, errBroken) {
		t.Errorf("DeclareCore() = %v", err)
	}
}

func TestACatalogThatCannotBeReadIsRefused(t *testing.T) {
	r := NewRegistry()
	for name, files := range map[string]fs.FS{
		"no folder":      fstest.MapFS{},
		"not JSON":       fstest.MapFS{"catalog/en.json": {Data: []byte("{")}},
		"an unknown key": fstest.MapFS{"catalog/en.json": {Data: []byte(`{"screen.x": {"panel": "p", "colour": "red"}}`)}},
		"a bad entry":    fstest.MapFS{"catalog/en.json": {Data: []byte(`{"screen.x": {"panel": "<b>"}}`)}},
	} {
		if err := declareFrom(r, files); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	// A file that lists but does not open.
	if err := declareFrom(r, listsOnly{fstest.MapFS{"catalog/en.json": {Data: []byte("{}")}}}); !errors.Is(err, errBroken) {
		t.Errorf("an unreadable file = %v", err)
	}
	if err := declareFrom(r, fstest.MapFS{"catalog/fr.json": {Data: []byte(`{"screen.x": {"panel": "p"}}`)}}); err != nil {
		t.Errorf("a locale file = %v", err)
	}
}

// listsOnly lists its files and fails to open them.
type listsOnly struct{ fstest.MapFS }

func (l listsOnly) Open(name string) (fs.File, error) {
	if name == "catalog" || name == "." {
		return l.MapFS.Open(name)
	}
	return nil, errBroken
}

func (listsOnly) ReadFile(string) ([]byte, error) { return nil, errBroken }

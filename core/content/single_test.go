package content_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/content"
)

// Spec: F-CONT-07, ADR-0055: global content and menus.

// site is a flow with a menu, a global and two collections, one of which has pages.
func site(t *testing.T) (f *flow, page, note content.Entry) {
	t.Helper()
	f = newFlow(t)
	ctx := t.Context()
	for _, c := range []content.Collection{
		{Handle: "pages", Name: "Pages", URLPattern: "/{slug}"},
		{Handle: "header", Name: "Header", Kind: content.KindMenu},
		{Handle: "site", Name: "Site", Kind: content.KindGlobal},
	} {
		var schema json.RawMessage
		if c.Kind != content.KindMenu {
			schema = json.RawMessage(`{"type": "object"}`)
		}
		if _, err := f.service.CreateCollection(ctx, c, schema); err != nil {
			t.Fatal(err)
		}
	}
	page = f.must(f.service.CreateEntry(ctx, content.Entry{Collection: "pages", Slug: "about", Data: json.RawMessage(`{"title": "About"}`)}))
	return f, page, f.create(ctx, "note", "Note")
}

func (f *flow) menu(data string) (content.Entry, error) {
	return f.service.CreateEntry(f.t.Context(), content.Entry{Collection: "header", Slug: "chosen", Data: json.RawMessage(data)})
}

func TestAGlobalAndAMenuHoldOneEntryPerLocale(t *testing.T) {
	f, _, _ := site(t)
	ctx := t.Context()
	for _, handle := range []string{"site", "header"} {
		first := f.must(f.service.CreateEntry(ctx, content.Entry{Collection: handle, Slug: "chosen", Data: json.RawMessage(`{}`)}))
		if first.Slug != handle {
			t.Errorf("slug = %q, want the handle", first.Slug)
		}
		if _, err := f.service.CreateEntry(ctx, content.Entry{Collection: handle, Data: json.RawMessage(`{}`)}); !errors.Is(err, content.ErrConflict) {
			t.Errorf("a second one: %v", err)
		}
		f.must(f.service.CreateEntry(ctx, content.Entry{Collection: handle, Locale: "fr", Data: json.RawMessage(`{}`)}))
		renamed := f.must(f.service.UpdateEntry(ctx, content.Entry{Collection: handle, ID: first.ID, Slug: "other", Data: json.RawMessage(`{}`)}))
		if renamed.Slug != handle {
			t.Errorf("renamed to %q", renamed.Slug)
		}
	}
}

func TestSingleCollectionsAreCheckedAndKeepTheirKind(t *testing.T) {
	f, _, _ := site(t)
	ctx := t.Context()
	object := json.RawMessage(`{"type": "object"}`)
	for name, c := range map[string]struct {
		collection content.Collection
		schema     json.RawMessage
	}{
		"a menu with a schema": {content.Collection{Handle: "m", Name: "M", Kind: content.KindMenu}, object},
		"a global with pages":  {content.Collection{Handle: "g", Name: "G", Kind: content.KindGlobal, URLPattern: "/{slug}"}, object},
		"a global of terms":    {content.Collection{Handle: "g", Name: "G", Kind: content.KindGlobal, Classification: true}, object},
		"an unknown kind":      {content.Collection{Handle: "g", Name: "G", Kind: "widget"}, object},
	} {
		if _, err := f.service.CreateCollection(ctx, c.collection, c.schema); !errors.Is(err, content.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	menu, err := f.service.Collection(ctx, "header")
	if err != nil {
		t.Fatal(err)
	}
	menu.Kind, menu.Name = content.KindEntries, "Top"
	if menu, err = f.service.UpdateCollection(ctx, menu); err != nil || menu.Kind != content.KindMenu {
		t.Errorf("UpdateCollection() = %+v, %v", menu, err)
	}
	if _, err := f.service.ReviseSchema(ctx, "header", 1, object); !errors.Is(err, content.ErrInvalid) {
		t.Errorf("revise a menu: %v", err)
	}
	if _, err := f.service.ReviseSchema(ctx, "missing", 1, object); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("revise nothing: %v", err)
	}
	// Site administrators manage them; the other default roles read them.
	all := "create all, delete all, publish all, read all, update all"
	for role, want := range map[string]string{"site_admin": all, "managing_editor": "read all", "editor": "read all", "ai_agent": "read all"} {
		if got := of(f.held("header"), role); got != want {
			t.Errorf("%s = %q, want %q", role, got, want)
		}
	}
}

func TestAMenuIsATreeOfSafeLinks(t *testing.T) {
	f, page, note := site(t)
	for name, data := range map[string]string{
		"a script":                `{"items": [{"label": "X", "url": "javascript:alert(1)"}]}`,
		"another host by stealth": `{"items": [{"label": "X", "url": "//evil.example"}]}`,
		"a control character":     `{"items": [{"label": "X", "url": "/a\tb"}]}`,
		"no label":                `{"items": [{"url": "/a"}]}`,
		"no target":               `{"items": [{"label": "X"}]}`,
		"two targets":             `{"items": [{"url": "/a", "entry": "` + page.ID + `"}]}`,
		"four levels":             `{"items": [{"label": "1", "url": "/", "children": [{"label": "2", "url": "/", "children": [{"label": "3", "url": "/", "children": [{"label": "4", "url": "/"}]}]}]}]}`,
		"no such entry":           `{"items": [{"entry": "00000000-0000-0000-0000-000000000000"}]}`,
		"an entry without a page": `{"items": [{"label": "X", "url": "/", "children": [{"entry": "` + note.ID + `"}]}]}`,
		"something else":          `{"items": [], "title": "X"}`,
	} {
		if _, err := f.menu(data); !errors.Is(err, content.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := f.menu(`{"items": [{"label": "Web", "url": "HTTPS://example.com"}, {"label": "Mail", "url": "mailto:a@example.com"},
		{"label": "Call", "url": "tel:+33100000000"}, {"label": "Top", "url": "#top"}, {"label": "Home", "url": "/"}]}`); err != nil {
		t.Fatal(err)
	}
}

// F-CONT-08: a linked entry is "used in" its menus, at any level.
func TestALinkedEntryIsUsedInTheMenu(t *testing.T) {
	f, page, _ := site(t)
	ctx := t.Context()
	data := `{"items": [{"label": "1", "url": "/", "children": [{"label": "2", "url": "/", "children": [{"entry": "` + page.ID + `"}]}]}]}`
	menu, err := f.menu(data)
	if err != nil {
		t.Fatal(err)
	}
	usage, err := f.service.UsedIn(ctx, "pages", page.ID)
	if err != nil || len(usage.Entries) != 1 || usage.Entries[0].ID != menu.ID {
		t.Fatalf("UsedIn() = %+v, %v", usage, err)
	}
	if err := f.service.DeleteEntry(ctx, "pages", page.ID); !errors.Is(err, content.ErrReferenced) {
		t.Errorf("DeleteEntry() = %v", err)
	}
	if err := f.service.DeleteEntry(ctx, "pages", page.ID, content.Confirmed()); err != nil {
		t.Fatal(err)
	}
	// A link already held stays, though its page is gone.
	if _, err := f.service.UpdateEntry(ctx, content.Entry{Collection: "header", ID: menu.ID, Data: json.RawMessage(data)}); err != nil {
		t.Errorf("saved again: %v", err)
	}
}

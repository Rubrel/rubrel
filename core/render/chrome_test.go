package render_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/pagecache"
)

// Spec: F-CONT-07, ADR-0055, ADR-0012: pages show the published menus and global content their
// template declares, and are never stale after one of them, or a linked page, changes.

type chromed struct {
	t       *testing.T
	service *content.Service
	site    *render.Site
}

func newChromed(t *testing.T) *chromed {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	cache := pagecache.New(pagecache.Config{})
	service := content.NewService(postgres.NewRepository(db), content.WithOnChange(func(_ context.Context, c content.Change) { cache.Purge(render.ChangeTags(c)...) }))
	manifest, err := render.ParseManifest("theme.json", []byte(`{"name": "t", "version": "1.0.0", "engine": "react",
		"templates": {"entry": {"menus": ["header", "missing"], "globals": ["site"]}, "404": {"menus": ["header"]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	engine := render.EngineFunc(func(_ context.Context, v render.View) (render.Page, error) {
		body, err := json.Marshal(map[string]any{"menus": v.Menus, "globals": v.Globals})
		return render.Page{Body: body}, err
	})
	site := &render.Site{Builder: &render.Builder{Content: service, Manifest: manifest}, Engine: engine, Mode: render.Public, Cache: cache}
	return &chromed{t: t, service: service, site: site}
}

func (c *chromed) collection(col content.Collection) {
	c.t.Helper()
	var schema json.RawMessage
	if col.Kind != content.KindMenu {
		schema = json.RawMessage(`{"type": "object"}`)
	}
	col.Name = col.Handle
	if _, err := c.service.CreateCollection(c.t.Context(), col, schema); err != nil {
		c.t.Fatal(err)
	}
}

func (c *chromed) entry(collection, slug, locale, data string) content.Entry {
	c.t.Helper()
	e, err := c.service.CreateEntry(c.t.Context(), content.Entry{Collection: collection, Slug: slug, Locale: locale, Data: json.RawMessage(data)})
	if err != nil {
		c.t.Fatal(err)
	}
	return e
}

func (c *chromed) publish(e content.Entry) {
	c.t.Helper()
	if _, err := c.service.Publish(c.t.Context(), e.Collection, e.ID, content.Transition{}); err != nil {
		c.t.Fatal(err)
	}
}

// sees checks the menus and global content the page at path shows.
func (c *chromed) sees(path, want string) {
	c.t.Helper()
	got := pageBody(c.site, path)
	if !strings.Contains(got, want) {
		c.t.Errorf("GET %s:\n got %s\nwant %s", path, got, want)
	}
}

func TestPagesShowPublishedMenusAndGlobals(t *testing.T) {
	c := newChromed(t)
	c.collection(content.Collection{Handle: "pages", URLPattern: "/{slug}"})
	home := c.entry("pages", "home", "", `{"title": "Home"}`)
	c.publish(home)
	c.sees("/home", `{"globals":null,"menus":null}`)

	// Made after the page was cached.
	c.collection(content.Collection{Handle: "header", Kind: content.KindMenu})
	c.collection(content.Collection{Handle: "site", Kind: content.KindGlobal})
	about := c.entry("pages", "about", "", `{"title": "About us"}`)
	menu := c.entry("header", "", "", `{"items": [{"entry": "`+about.ID+`"}, {"label": "Here", "url": "/home"},
		{"label": "More", "entry": "`+about.ID+`", "children": [{"label": "Web", "url": "https://example.com"}]}]}`)
	global := c.entry("site", "", "", `{"text": "One"}`)
	c.sees("/home", `{"globals":null,"menus":null}`) // drafts are not public
	c.publish(menu)
	c.publish(global)
	// The linked page is offline: its link is gone, or stays as a heading.
	c.sees("/home", `{"globals":{"site":{"text":"One"}},"menus":{"header":[{"label":"Here","url":"/home","current":true},{"label":"More","children":[{"label":"Web","url":"https://example.com"}]}]}}`)
	c.publish(about)
	c.sees("/home", `"header":[{"label":"About us","url":"/about"}`)

	if _, err := c.service.UpdateEntry(t.Context(), content.Entry{Collection: "site", ID: global.ID, Data: json.RawMessage(`{"text": "Two"}`)}); err != nil {
		t.Fatal(err)
	}
	c.sees("/home", `"text":"One"`)
	c.publish(global)
	c.sees("/home", `"text":"Two"`)

	if _, err := c.service.UpdateEntry(t.Context(), content.Entry{Collection: "pages", ID: about.ID, Slug: "who", Data: json.RawMessage(`{"title": "Who"}`)}); err != nil {
		t.Fatal(err)
	}
	c.publish(about)
	c.sees("/home", `{"label":"Who","url":"/who"}`)
	c.sees("/nothing", `"label":"Who"`)
}

// A menu in the page's locale wins over the default one, and only default-locale entries have a page
// without {locale} in their address.
func TestMenusFollowTheLocale(t *testing.T) {
	c := newChromed(t)
	c.collection(content.Collection{Handle: "pages", URLPattern: "/{locale}/{slug}"})
	c.collection(content.Collection{Handle: "notes", URLPattern: "/notes/{slug}"})
	c.collection(content.Collection{Handle: "header", Kind: content.KindMenu})
	english, french := c.entry("pages", "a", "", `{}`), c.entry("pages", "a", "fr", `{}`)
	hidden := c.entry("notes", "b", "fr", `{}`)
	for _, e := range []content.Entry{english, french, hidden} {
		c.publish(e)
	}
	c.publish(c.entry("header", "", "", `{"items": [{"label": "English", "url": "/"}, {"entry": "`+hidden.ID+`"}]}`))
	c.sees("/fr/a", `"header":[{"label":"English","url":"/"}]`)
	c.publish(c.entry("header", "", "fr", `{"items": [{"label": "Français", "url": "/"}]}`))
	c.sees("/fr/a", `"Français"`)
	c.sees("/en/a", `"English"`)
}

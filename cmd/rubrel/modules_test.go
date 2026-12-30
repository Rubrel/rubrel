package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/events"
	"github.com/rubrel/rubrel/core/extension"
	"github.com/rubrel/rubrel/core/extension/points"
	"github.com/rubrel/rubrel/core/help"
	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/search"
	"github.com/rubrel/rubrel/core/server"
)

// house is a module that uses every mechanism, as a site would write one.
type house struct{ heard []string }

func (*house) Manifest() extension.Manifest {
	return extension.Manifest{ID: "house", Name: "House rules", Description: "A module of the tests.", Version: "1.0.0",
		Capabilities: []extension.Capability{points.PageMeta.Capability(), points.Publish.Capability(), points.SearchIndex.Capability(),
			extension.Listening(events.ContentChanged), extension.Help("screen.house")}}
}

func (m *house) Register(r *extension.Registrar) {
	points.PageMeta.Add(r, func(_ context.Context, meta render.EntryMeta, page render.EntryPage) render.EntryMeta {
		meta.Title = "House: " + page.Slug
		return meta
	})
	points.Publish.Add(r, func(_ context.Context, p points.Publication, next func() error) error {
		if strings.Contains(p.Data, "lorem") {
			return extension.Refuse("Replace the placeholder text first.")
		}
		if strings.Contains(p.Data, "explode") {
			panic("explode")
		}
		return next()
	})
	points.SearchIndex.Replace(r, emptyIndex{})
	extension.On(r, events.ContentChanged, func(_ context.Context, c content.Change) error {
		m.heard = append(m.heard, c.Action)
		return nil
	})
	r.Help("en", map[string]help.Entry{"screen.house": {Hint: "House rules."}})
}

type emptyIndex struct{ search.Index }

// assembled is the server with these modules of the site, and what is accepted of them.
func assembled(t *testing.T, accepted extension.Accepted, site ...extension.Module) (*person, *database.Pool) {
	t.Helper()
	databaseURL := testDatabaseURL(t)
	db, err := postgres.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	state, err := openSharing(t.Context(), env(nil))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(state.close)
	modules, err := newModules(db, site)
	if err != nil {
		t.Fatal(err)
	}
	cfg, closeSite, err := assembleOn(t.Context(), env(nil), db, "key", false, state, modules)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeSite)
	if err := cfg.Extensions.Apply(accepted); err != nil {
		t.Fatal(err)
	}
	served := httptest.NewServer(server.Handler(cfg))
	t.Cleanup(served.Close)
	var printed strings.Builder
	if err := createAdmin(t.Context(), []string{"modules@example.com"}, env(map[string]string{databaseURLEnv: databaseURL}), &printed); err != nil {
		t.Fatal(err)
	}
	p := &person{t: t, url: served.URL, token: strings.TrimSpace(printed.String())}
	p.signInWithoutTheme()
	return p, db
}

// newsEntry makes an entry whose title is this, and returns the path of its publication.
func newsEntry(p *person, slug, title string) string {
	p.t.Helper()
	e := p.admin(http.MethodPost, "/collections/news/entries", `{"slug": "`+slug+`", "data": {"title": "`+title+`"}}`, http.StatusCreated)
	return "/collections/news/entries/" + e["id"].(string) + "/publish"
}

func makeNews(p *person) {
	p.t.Helper()
	p.admin(http.MethodPost, "/collections", `{"handle": "news", "name": "News", "schema": {"type": "object", "properties": {"title": {"type": "string"}}}}`, http.StatusCreated)
}

// F-EXT-03, ADR 0100: on the assembled server an accepted module refuses a publication in its own words,
// a module that panics refuses it without a word and is audited, and the module hears what is committed.
func TestAnAcceptedModuleGuardsPublications(t *testing.T) {
	m := &house{}
	all := make([]string, 0, len(m.Manifest().Capabilities))
	for _, c := range m.Manifest().Capabilities {
		all = append(all, c.String())
	}
	p, db := assembled(t, extension.Accepted{"house": all}, m)
	makeNews(p)

	refused := p.admin(http.MethodPost, newsEntry(p, "draft", "lorem ipsum"), `{"revision": 1}`, http.StatusConflict)
	if refused["detail"] != "Replace the placeholder text first. (house)" {
		t.Errorf("refusal = %v", refused)
	}
	broken := p.admin(http.MethodPost, newsEntry(p, "broken", "explode"), `{"revision": 1}`, http.StatusInternalServerError)
	if detail, told := broken["detail"].(string); told && detail != "" {
		t.Errorf("a failure tells %q", detail)
	}
	p.admin(http.MethodPost, newsEntry(p, "fine", "Fine"), `{"revision": 1}`, http.StatusOK)
	if last := m.heard[len(m.heard)-1]; last != "entries.publish" {
		t.Errorf("heard %v", m.heard)
	}
	var live int
	if err := db.QueryRow(t.Context(), `SELECT count(*) FROM entries WHERE published_revision IS NOT NULL`).Scan(&live); err != nil || live != 1 {
		t.Errorf("%d entries online, %v", live, err)
	}
	if entries := p.admin(http.MethodGet, "/admin/help?locale=en", "", http.StatusOK)["entries"].(map[string]any); entries["screen.house"] == nil {
		t.Error("the module's help is not served")
	}
}

// F-EXT-02: until it is accepted the same module changes nothing.
func TestAModuleThatIsNotAcceptedDoesNothing(t *testing.T) {
	m := &house{}
	p, _ := assembled(t, nil, m)
	makeNews(p)
	p.admin(http.MethodPost, newsEntry(p, "draft", "lorem ipsum"), `{"revision": 1}`, http.StatusOK)
	if len(m.heard) != 0 {
		t.Errorf("heard %v", m.heard)
	}
}

// F-EXT-03: the modules have the last word on a page's title, and may replace the index of the search.
func TestThePointsAreWired(t *testing.T) {
	texts := help.NewRegistry()
	host, err := extension.NewHost(extension.Config{Core: []extension.Module{&house{}}, Help: texts})
	if err != nil {
		t.Fatal(err)
	}
	if got := entryMeta(host)(t.Context(), render.EntryMeta{Title: "x", Description: "kept"}, render.EntryPage{Slug: "a"}); got != (render.EntryMeta{Title: "House: a", Description: "kept"}) {
		t.Errorf("meta = %+v", got)
	}
	service := &search.Service{}
	if err := attachSearch(&server.Config{Extensions: host}, service, nil, site{}, "0", nil); err != nil {
		t.Fatal(err)
	}
	if _, replaced := service.Index.(emptyIndex); !replaced {
		t.Errorf("index = %T", service.Index)
	}
}

// A module that cannot be registered stops the server, and says why.
func TestAModuleThatIsWrongStopsTheServer(t *testing.T) {
	if _, err := newModules(nil, []extension.Module{&house{}, &house{}}); err == nil || !strings.Contains(err.Error(), "house") {
		t.Errorf("newModules() = %v", err)
	}
	if siteModules() != nil {
		t.Error("the product ships with modules of a site")
	}
}

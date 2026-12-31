package render_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/markdown"
	"github.com/rubrel/rubrel/core/render/pagecache"
)

// Spec: F-CONT-06, ADR-0082: the page of a term lists the published entries tagged with it or with a
// term below it, and is renewed when one of them is published or taken offline.

// termSite is a published site of topics (a tree), posts that carry them, and notes that do not have a page.
type termSite struct {
	service            *content.Service
	site               *render.Site
	news, local, sport string
	create             func(handle, slug, data string) string
	collection         func(c content.Collection, fields ...model.Field)
}

// listedItems prints the template, the list of a page and the links to its neighbours.
func listedItems(_ context.Context, v render.View) (render.Page, error) {
	var items []string
	if v.List != nil {
		for _, i := range v.List.Items {
			items = append(items, i.Title+"="+i.URL)
		}
	}
	links := ""
	if v.List != nil && v.List.NextURL+v.List.PreviousURL != "" {
		links = " next=" + v.List.NextURL + " previous=" + v.List.PreviousURL + " "
	}
	return render.Page{Body: []byte("<p>" + v.Template + " [" + strings.Join(items, " ") + "]" + links + "</p>")}, nil
}

func newTermSite(t *testing.T) *termSite {
	t.Helper()
	db := databasetest.Open(t)
	ctx := t.Context()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	cache := pagecache.New(pagecache.Config{})
	service := content.NewService(postgres.NewRepository(db), content.WithOnChange(func(_ context.Context, c content.Change) { cache.Purge(render.ChangeTags(c)...) }))
	title := model.Field{Key: "title", Type: model.Text}
	collection := func(c content.Collection, fields ...model.Field) {
		t.Helper()
		schema, err := service.CompileModel(ctx, model.Model{Blueprints: []model.Blueprint{{Key: "default", Fields: fields}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := service.CreateCollection(ctx, c, schema); err != nil {
			t.Fatal(err)
		}
	}
	collection(content.Collection{Handle: "topics", Name: "Topics", URLPattern: "/topics/{slug}", Classification: true, Sort: content.SortAsTree},
		title, model.Field{Key: "parent", Type: model.Reference, To: []string{"topics"}})
	collection(content.Collection{Handle: "posts", Name: "Posts", URLPattern: "/blog/{slug}"}, title,
		model.Field{Key: "topic", Type: model.Reference, To: []string{"topics"}},
		model.Field{Key: "tags", Type: model.Reference, To: []string{"topics"}, Multiple: true})
	collection(content.Collection{Handle: "notes", Name: "Notes"}, title, model.Field{Key: "topic", Type: model.Reference, To: []string{"topics"}})
	s := &termSite{service: service, collection: collection}
	s.create = func(handle, slug, data string) string {
		t.Helper()
		e, err := service.CreateEntry(ctx, content.Entry{Collection: handle, Slug: slug, Data: json.RawMessage(data)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := service.Publish(ctx, handle, e.ID, content.Transition{}); err != nil {
			t.Fatal(err)
		}
		return e.ID
	}
	s.news = s.create("topics", "news", `{"title": "News"}`)
	s.local = s.create("topics", "local", fmt.Sprintf(`{"title": "Local", "parent": %q}`, s.news))
	s.sport = s.create("topics", "sport", `{"title": "Sport"}`)
	manifest, err := render.ParseManifest("theme.json", []byte(`{"name": "t", "version": "1.0.0", "engine": "react", "templates": {"entry": {}, "404": {}}}`))
	if err != nil {
		t.Fatal(err)
	}
	s.site = &render.Site{Builder: &render.Builder{Content: service, Manifest: manifest}, Engine: render.EngineFunc(listedItems), Mode: render.Public, Cache: cache}
	return s
}

func TestTheTermPageListsWhatIsTaggedWithIt(t *testing.T) {
	s := newTermSite(t)
	page := func(path string) string { return pageBody(s.site, path) }
	s.create("posts", "budget", fmt.Sprintf(`{"title": "Budget", "topic": %q}`, s.news))
	s.create("posts", "market", fmt.Sprintf(`{"title": "Market", "tags": [%q]}`, s.local))
	s.create("posts", "match", fmt.Sprintf(`{"title": "Match", "topic": %q, "tags": [%q]}`, s.sport, s.sport))
	s.create("notes", "private", fmt.Sprintf(`{"title": "Private", "topic": %q}`, s.news)) // no page: not listed
	if _, err := s.service.CreateEntry(t.Context(), content.Entry{Collection: "posts", Slug: "draft", Data: json.RawMessage(fmt.Sprintf(`{"title": "Draft", "topic": %q}`, s.news))}); err != nil {
		t.Fatal(err)
	}

	// The parent term lists its own entries and its children's; a draft and a collection without a page are left out.
	got := page("/topics/news")
	for _, want := range []string{"Budget=/blog/budget", "Market=/blog/market"} {
		if !strings.Contains(got, want) {
			t.Errorf("/topics/news = %s, want %s", got, want)
		}
	}
	for _, not := range []string{"Draft", "Private", "Match"} {
		if strings.Contains(got, not) {
			t.Errorf("/topics/news lists %s: %s", not, got)
		}
	}
	if got := page("/topics/local"); !strings.Contains(got, "Market") || strings.Contains(got, "Budget") {
		t.Errorf("/topics/local = %s: a child does not list its parent's entries", got)
	}
	// An entry tagged twice with the same term is listed once.
	if got := page("/topics/sport"); strings.Count(got, "Match") != 1 {
		t.Errorf("/topics/sport = %s", got)
	}
	// An ordinary entry page carries no list.
	if got := page("/blog/budget"); !strings.Contains(got, "[]") {
		t.Errorf("/blog/budget = %s", got)
	}
}

// Spec: F-CONT-06, ADR-0051: a term with more entries than a page holds has numbered pages, as an index.
func TestATermHasPages(t *testing.T) {
	s := newTermSite(t)
	s.site.Builder.SiteURL, s.site.Markdown = "https://site.example", &markdown.Writer{}
	for i := range 51 {
		s.create("posts", fmt.Sprintf("post-%02d", i), fmt.Sprintf(`{"title": "Post %02d", "topic": %q}`, i, s.news))
	}
	contains := func(path, accept string, status int, parts ...string) {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Accept", accept)
		got := httptest.NewRecorder()
		s.site.ServeHTTP(got, request)
		if got.Code != status {
			t.Errorf("%s = %d, want %d: %s", path, got.Code, status, got.Body)
		}
		for _, part := range parts {
			if !strings.Contains(got.Body.String(), part) {
				t.Errorf("%s has no %q: %s", path, part, got.Body)
			}
		}
	}
	// The newest change comes first, so the oldest is alone on the last page.
	contains("/topics/news", "text/html", http.StatusOK, "Post 50=/blog/post-50", "Post 01=/blog/post-01]", "next=/topics/news/page/2 previous= ",
		`<link rel="canonical" href="https://site.example/topics/news">`)
	contains("/topics/news/page/2", "text/html", http.StatusOK, "[Post 00=/blog/post-00]", "next= previous=/topics/news ",
		`<link rel="canonical" href="https://site.example/topics/news/page/2">`)
	// A later page is the rest of the list in Markdown too.
	contains("/topics/news/page/2", "text/markdown", http.StatusOK, "# News", "[Post 00](https://site.example/blog/post-00)", "[Newer entries](https://site.example/topics/news)")
	// Past the end, page 1 by another address, an unknown term, a term without a second page, an entry that is no term.
	for _, path := range []string{"/topics/news/page/3", "/topics/news/page/1", "/topics/none/page/2", "/topics/sport/page/2", "/blog/post-01/page/2"} {
		contains(path, "text/html", http.StatusNotFound)
	}

	// Entries of two collections are put in one order, over the pages.
	s.collection(content.Collection{Handle: "events", Name: "Events", URLPattern: "/events/{slug}"},
		model.Field{Key: "title", Type: model.Text}, model.Field{Key: "topic", Type: model.Reference, To: []string{"topics"}})
	for i := range 60 {
		s.create("events", fmt.Sprintf("event-%02d", i), fmt.Sprintf(`{"title": "Event %02d", "topic": %q}`, i, s.news))
	}
	contains("/topics/news", "text/html", http.StatusOK, "[Event 59=", "Event 10=/events/event-10]")
	contains("/topics/news/page/2", "text/html", http.StatusOK, "[Event 09=", "Event 00=/events/event-00 Post 50=", "Post 11=/blog/post-11]", "next=/topics/news/page/3 previous=/topics/news ")
	contains("/topics/news/page/3", "text/html", http.StatusOK, "[Post 10=", "Post 00=/blog/post-00]", "next= previous=/topics/news/page/2 ")
	contains("/topics/news/page/21", "text/html", http.StatusNotFound)
}

// Spec: F-CONT-06, ADR-0041: the preview of a term lists what visitors will find under it, and no draft.
func TestThePreviewOfATermListsItsEntries(t *testing.T) {
	s := newTermSite(t)
	s.create("posts", "budget", fmt.Sprintf(`{"title": "Budget", "topic": %q}`, s.news))
	if _, err := s.service.CreateEntry(t.Context(), content.Entry{Collection: "posts", Slug: "draft", Data: json.RawMessage(fmt.Sprintf(`{"title": "Draft", "topic": %q}`, s.news))}); err != nil {
		t.Fatal(err)
	}
	term, err := s.service.Entry(t.Context(), "topics", s.news)
	if err != nil {
		t.Fatal(err)
	}
	built, err := s.site.Builder.ForEntry(t.Context(), term, "nonce")
	if err != nil || built.View.List == nil || len(built.View.List.Items) != 1 || built.View.List.Items[0].Title != "Budget" {
		t.Errorf("ForEntry() = %+v, %v", built.View.List, err)
	}
}

// What is published renews the page; so does what is taken offline.
func TestTheTermPageIsRenewedWhenItsEntriesChange(t *testing.T) {
	s := newTermSite(t)
	page := func() string { return pageBody(s.site, "/topics/news") }
	if got := page(); strings.Contains(got, "Vote") {
		t.Fatalf("/topics/news = %s", got)
	}
	s.create("posts", "vote", fmt.Sprintf(`{"title": "Vote", "topic": %q}`, s.news))
	if got := page(); !strings.Contains(got, "Vote") {
		t.Errorf("a new entry did not reach the term page: %s", got)
	}
	id := s.create("posts", "gone", fmt.Sprintf(`{"title": "Gone", "tags": [%q]}`, s.news))
	if !strings.Contains(page(), "Gone") {
		t.Fatal("not listed")
	}
	if _, err := s.service.Unpublish(t.Context(), "posts", id, content.Transition{}); err != nil {
		t.Fatal(err)
	}
	if got := page(); strings.Contains(got, "Gone") {
		t.Errorf("an entry taken offline is still listed: %s", got)
	}
}

// Spec: F-CONT-01, ADR-0078, ADR-0082: the index of a collection sorted by hand lists its entries in the
// order its editors gave, once they are placed; a collection sorted by date lists the newest change first.
func TestAnIndexFollowsTheOrderEditorsGave(t *testing.T) {
	db := databasetest.Open(t)
	ctx := t.Context()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	cache := pagecache.New(pagecache.Config{})
	service := content.NewService(postgres.NewRepository(db), content.WithOnChange(func(_ context.Context, c content.Change) { cache.Purge(render.ChangeTags(c)...) }))
	faq := publishedCollection(t, service, content.Collection{Handle: "faq", Name: "FAQ", URLPattern: "/faq/{slug}", Sort: content.SortManual})
	publishedCollection(t, service, content.Collection{Handle: "news", Name: "News", URLPattern: "/news/{slug}"})
	manifest, err := render.ParseManifest("theme.json", []byte(`{"name": "t", "version": "1.0.0", "engine": "react", "templates": {"entry": {}, "index": {}, "404": {}}}`))
	if err != nil {
		t.Fatal(err)
	}
	engine := render.EngineFunc(func(_ context.Context, v render.View) (render.Page, error) {
		var titles []string
		for _, i := range v.List.Items {
			titles = append(titles, i.Title)
		}
		return render.Page{Body: []byte("<p>" + strings.Join(titles, ",") + "</p>")}, nil
	})
	site := &render.Site{Builder: &render.Builder{Content: service, Manifest: manifest}, Engine: engine, Mode: render.Public, Cache: cache}
	if got := pageBody(site, "/faq"); !strings.Contains(got, "one,two,three") {
		t.Fatalf("/faq before placing = %s", got)
	}
	if err := service.Reorder(ctx, "faq", []string{faq[2], faq[0], faq[1]}); err != nil {
		t.Fatal(err)
	}
	if got := pageBody(site, "/faq"); !strings.Contains(got, "three,one,two") {
		t.Errorf("/faq after placing = %s: the order did not reach the page", got)
	}
	// Newest change first: the entry published last comes first.
	if got := pageBody(site, "/news"); !strings.Contains(got, "three,two,one") {
		t.Errorf("/news = %s", got)
	}
}

// publishedCollection makes a collection of three published entries, one, two and three, and returns their IDs.
func publishedCollection(t *testing.T, service *content.Service, c content.Collection) []string {
	t.Helper()
	if _, err := service.CreateCollection(t.Context(), c, json.RawMessage(`{"type": "object"}`)); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, slug := range []string{"one", "two", "three"} {
		e, err := service.CreateEntry(t.Context(), content.Entry{Collection: c.Handle, Slug: slug, Data: json.RawMessage(`{"title": "` + slug + `"}`)})
		if err == nil {
			_, err = service.Publish(t.Context(), c.Handle, e.ID, content.Transition{})
		}
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, e.ID)
	}
	return ids
}

// Spec: F-I18N-01, ADR-0091: a translated term lists the entries of its own language, those whose
// shared field still points to the term in the source language included.
func TestTheTermPageOfAnotherLanguage(t *testing.T) {
	s := newTermSite(t)
	ctx := t.Context()
	if _, err := s.service.SaveLocales(ctx, json.RawMessage(`{"default": "en", "others": ["fr"]}`)); err != nil {
		t.Fatal(err)
	}
	translate := func(collection, id, slug, data string) {
		t.Helper()
		e, err := s.service.CreateTranslation(ctx, collection, id, "fr", slug)
		if err == nil {
			_, err = s.service.UpdateEntry(ctx, content.Entry{Collection: collection, ID: e.ID, Data: json.RawMessage(data)})
		}
		if err == nil {
			_, err = s.service.Publish(ctx, collection, e.ID, content.Transition{})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	post := s.create("posts", "story", fmt.Sprintf(`{"title": "Story", "topic": %q}`, s.sport))
	translate("topics", s.sport, "le-sport", `{"title": "Le sport"}`)
	translate("posts", post, "recit", fmt.Sprintf(`{"title": "Récit", "topic": %q}`, s.sport))
	if got := pageBody(s.site, "/fr/topics/le-sport"); !strings.Contains(got, "<p>entry [Récit=/fr/blog/recit]</p>") {
		t.Errorf("%s", got)
	}
	for i := range 51 {
		s.create("posts", fmt.Sprintf("more-%02d", i), fmt.Sprintf(`{"title": "More %02d", "topic": %q}`, i, s.sport))
	}
	languagesOf(t, s.site.Builder, "/topics/sport", true)
	languagesOf(t, s.site.Builder, "/topics/sport/page/2", false)
}

// languagesOf checks that a page of the sport leads to its first page in French. A later page does not tell search
// engines that the two are the same.
func languagesOf(t *testing.T, b *render.Builder, path string, alternates bool) {
	t.Helper()
	built, err := b.Build(t.Context(), render.Request{Path: path, Mode: render.Public})
	if err != nil {
		t.Fatal(err)
	}
	if l := built.View.Languages; len(l) != 2 || l[1].URL != "/fr/topics/le-sport" {
		t.Errorf("%s: languages = %+v", path, l)
	}
	if got := len(built.Alternates) > 0; got != alternates {
		t.Errorf("%s: alternates = %+v", path, built.Alternates)
	}
}

package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-RECH-02, ADR 0076: the assembled site on PostgreSQL, with the demo theme in templ. What a
// visitor searches is what is published, at the moment it is published, by the page and by the API.

// searchSite assembles the site with search settings of its own.
func searchSite(t *testing.T, rate string) (cfg server.Config, get fetch) {
	t.Helper()
	ctx := t.Context()
	db, err := openDatabase(ctx, env(map[string]string{databaseURLEnv: testDatabaseURL(t)}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	theme, err := filepath.Abs("../../themes/demo")
	if err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{themeDirEnv: theme, engineEnv: "templ", siteURLEnv: "https://site.example", searchRateEnv: rate}
	cfg, closeSite, err := assemble(ctx, env(vars), db, "", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeSite)
	return cfg, getter(server.Handler(cfg))
}

func publishEntry(t *testing.T, cfg server.Config, collection, slug, data string) content.Entry {
	t.Helper()
	ctx := t.Context()
	e, err := cfg.Content.CreateEntry(ctx, content.Entry{Collection: collection, Slug: slug, Data: json.RawMessage(data)})
	if err != nil {
		t.Fatal(err)
	}
	if e, err = cfg.Content.Publish(ctx, collection, e.ID, content.Transition{}); err != nil {
		t.Fatal(err)
	}
	return e
}

type searchBody struct {
	Query  string `json:"query"`
	Mode   string `json:"mode"`
	Fuzzy  bool   `json:"fuzzy"`
	Total  int    `json:"total"`
	Hits   []struct{ Title, URL, Collection string }
	Facets []struct {
		Collection string
		Count      int
	}
}

func apiSearch(t *testing.T, get fetch, query string) searchBody {
	t.Helper()
	rec := get("/api/v1/search?"+query, "")
	var body searchBody
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
		t.Fatalf("GET /api/v1/search?%s = %d %s", query, rec.Code, rec.Body)
	}
	return body
}

func TestSearchFollowsWhatIsPublished(t *testing.T) {
	cfg, get := searchSite(t, "")
	ctx := t.Context()
	for _, c := range []content.Collection{
		{Handle: "journal", Name: "Journal", URLPattern: "/journal/{slug}", Sort: content.SortByDate},
		{Handle: "notes", Name: "Notes", URLPattern: "/notes/{slug}"},
		{Handle: "data", Name: "Data"},
	} {
		if _, err := cfg.Content.CreateCollection(ctx, c, json.RawMessage(`{"type": "object"}`)); err != nil {
			t.Fatal(err)
		}
	}
	hello := publishEntry(t, cfg, "journal", "hello", `{"title": "Compost heap", "body": {"type": "doc", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "Turn the compost every week."}]}]}}`)
	note := publishEntry(t, cfg, "notes", "short", `{"title": "Compost note"}`)
	publishEntry(t, cfg, "data", "rows", `{"title": "Compost rows"}`) // a collection without pages
	if _, err := cfg.Content.CreateEntry(ctx, content.Entry{Collection: "journal", Slug: "draft", Data: json.RawMessage(`{"title": "Compost draft"}`)}); err != nil {
		t.Fatal(err)
	}

	page := get("/search?q=compost", "text/html")
	for _, want := range []string{`<form role="search" method="get" action="/search"`, `href="/journal/hello"`, "<mark>compost</mark>", `aria-label="Filter by collection"`,
		"Compost note", "3 results", `<meta name="robots" content="noindex">`} {
		if want == "3 results" {
			want = "2 results" // the collection without pages is not on the public site
		}
		if !strings.Contains(page.Body.String(), want) {
			t.Errorf("the page misses %q: %s", want, page.Body)
		}
	}
	for _, never := range []string{"Compost draft", "Compost rows"} {
		if strings.Contains(page.Body.String(), never) {
			t.Errorf("the page shows %q", never)
		}
	}
	if page.Code != http.StatusOK || page.Header().Get("X-Robots-Tag") != "noindex, follow" {
		t.Errorf("%d %v", page.Code, page.Header())
	}
	md := get("/search?q=compost", "text/markdown")
	if !strings.Contains(md.Body.String(), "[Compost heap](https://site.example/journal/hello)") {
		t.Errorf("Markdown: %s", md.Body)
	}

	checkAPIAnswers(t, cfg, get, hello, note)
}

// checkAPIAnswers follows an entry through the API as it is edited, published, withdrawn and deleted.
func checkAPIAnswers(t *testing.T, cfg server.Config, get fetch, hello, note content.Entry) {
	t.Helper()
	ctx := t.Context()
	body := apiSearch(t, get, "q=compost&limit=1")
	if body.Total != 2 || len(body.Hits) != 1 || len(body.Facets) != 2 || body.Mode != "keyword" || body.Hits[0].URL == "" {
		t.Fatalf("API = %+v", body)
	}
	if body = apiSearch(t, get, "q=compost&collection=notes&mode=hybrid"); body.Total != 1 || len(body.Facets) != 2 || body.Mode != "keyword" {
		t.Fatalf("a filter and a mode without meaning = %+v", body)
	}

	// Editing does not change what is found until the edit is published.
	if _, err := cfg.Content.UpdateEntry(ctx, content.Entry{Collection: "journal", ID: hello.ID, Slug: "hello", Data: json.RawMessage(`{"title": "Orchids"}`)}); err != nil {
		t.Fatal(err)
	}
	if body = apiSearch(t, get, "q=orchids"); body.Total != 0 {
		t.Fatalf("an unpublished edit is found: %+v", body)
	}
	if body = apiSearch(t, get, "q=compost"); body.Total != 2 {
		t.Fatalf("an unpublished edit hides the published copy: %+v", body)
	}
	if _, err := cfg.Content.Publish(ctx, "journal", hello.ID, content.Transition{}); err != nil {
		t.Fatal(err)
	}
	if body = apiSearch(t, get, "q=orchids"); body.Total != 1 {
		t.Fatalf("a published edit is not found: %+v", body)
	}

	// Offline and deleted entries leave the results at once, though answers are kept for a while.
	if _, err := cfg.Content.Unpublish(ctx, "journal", hello.ID, content.Transition{}); err != nil {
		t.Fatal(err)
	}
	if body = apiSearch(t, get, "q=orchids"); body.Total != 0 {
		t.Fatalf("an unpublished entry is found: %+v", body)
	}
	if err := cfg.Content.DeleteEntry(ctx, "notes", note.ID); err != nil {
		t.Fatal(err)
	}
	if body = apiSearch(t, get, "q=compost"); body.Total != 0 {
		t.Fatalf("a deleted entry is found: %+v", body)
	}
	none := get("/search?q=compost", "text/html")
	if !strings.Contains(none.Body.String(), "No results") || none.Code != http.StatusOK {
		t.Errorf("%d %s", none.Code, none.Body)
	}
}

func TestSearchToleratesTyposAndRefusesBadQueries(t *testing.T) {
	cfg, get := searchSite(t, "")
	if _, err := cfg.Content.CreateCollection(t.Context(), content.Collection{Handle: "journal", Name: "Journal", URLPattern: "/journal/{slug}"}, json.RawMessage(`{"type": "object"}`)); err != nil {
		t.Fatal(err)
	}
	publishEntry(t, cfg, "journal", "garden", `{"title": "Introduction to gardening"}`)
	body := apiSearch(t, get, "q=gardning")
	if !body.Fuzzy || body.Total != 1 {
		t.Fatalf("a misspelling = %+v", body)
	}
	if page := get("/search?q=gardning", "text/html"); !strings.Contains(page.Body.String(), "These are close matches") {
		t.Errorf("the page does not say the matches are close: %s", page.Body)
	}
	for _, query := range []string{"q=", "", "q=x&limit=999", "q=x&offset=-1", "q=x&mode=magic", "q=x&locale=a+b", "q=x&unknown=1", "q=" + strings.Repeat("a", 300)} {
		if rec := get("/api/v1/search?"+query, ""); rec.Code != http.StatusBadRequest || rec.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("?%.30s: %d %s", query, rec.Code, rec.Body)
		}
	}
	// A page of a query too long is cut to the limit, not refused: it is a form a visitor typed in.
	if rec := get("/search?q="+strings.Repeat("a", 300), "text/html"); rec.Code != http.StatusOK {
		t.Errorf("a long query on the page: %d", rec.Code)
	}
}

func TestSearchIsRateLimitedAndTheLimitIsConfigured(t *testing.T) {
	_, get := searchSite(t, "2")
	for i := range 2 {
		if rec := get("/api/v1/search?q=a", ""); rec.Code != http.StatusOK {
			t.Fatalf("search %d: %d", i+1, rec.Code)
		}
	}
	rec := get("/search?q=a", "text/html")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("the third search: %d %v", rec.Code, rec.Header())
	}
	if rec := get("/", "text/html"); rec.Code != http.StatusOK {
		t.Errorf("the home page is limited too: %d", rec.Code)
	}

	// 0 turns the limit off; anything else that is not a number is refused at start.
	_, free := searchSite(t, "0")
	for range 30 {
		if rec := free("/api/v1/search?q=a", ""); rec.Code != http.StatusOK {
			t.Fatalf("an unlimited search: %d", rec.Code)
		}
	}
	for _, bad := range []string{"fast", "-1"} {
		err := attachSearch(&server.Config{}, nil, nil, site{}, bad, nil)
		if err == nil || !strings.Contains(err.Error(), searchRateEnv) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

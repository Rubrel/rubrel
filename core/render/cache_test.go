package render

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/blocks"
	"github.com/rubrel/rubrel/core/render/markdown"
	"github.com/rubrel/rubrel/core/render/pagecache"
)

// Spec: ADR-0012 (full-page cache, tags, soft and hard TTL), ADR-0039 (cached pages stay up when the
// renderer is down).

type tick struct{ now time.Time }

func (c *tick) Now() time.Time { return c.now }

func cachedSite(t *testing.T, engine Engine) (*Site, *tick) {
	t.Helper()
	clock := &tick{time.Unix(1_000_000, 0)}
	site := &Site{Builder: &Builder{Content: sampleContent(), Manifest: demoManifest(t)}, Engine: engine, Mode: Public,
		Cache: pagecache.New(pagecache.Config{SoftTTL: time.Minute, HardTTL: time.Hour, Now: clock.Now})}
	return site, clock
}

func counting(page Page) (*atomic.Int32, Engine) {
	var calls atomic.Int32
	return &calls, EngineFunc(func(_ context.Context, v View) (Page, error) {
		calls.Add(1)
		slug := v.Template
		if v.Entry != nil {
			slug = v.Entry.Slug
		}
		page.Body = []byte("<style nonce=\"" + v.Nonce + "\"></style><p>" + slug + "</p>")
		return page, nil
	})
}

func TestPublicPagesAreCachedAndEveryVisitorGetsItsOwnNonce(t *testing.T) {
	calls, engine := counting(Page{Head: Head{Title: "t"}})
	site, _ := cachedSite(t, engine)
	first := get(site, http.MethodGet, "/blog/hello")
	second := get(site, http.MethodGet, "/blog/hello")
	if calls.Load() != 1 || first.Header().Get("X-Rubrel-Cache") != "miss" || second.Header().Get("X-Rubrel-Cache") != "hit" {
		t.Fatalf("%d renders, %q then %q", calls.Load(), first.Header().Get("X-Rubrel-Cache"), second.Header().Get("X-Rubrel-Cache"))
	}
	for _, rec := range []*httptest.ResponseRecorder{first, second} {
		csp := rec.Header().Get("Content-Security-Policy")
		nonce := strings.TrimSuffix(strings.SplitN(csp, "'nonce-", 3)[1], "'; script-src ")
		if len(nonce) < 10 || !strings.Contains(rec.Body.String(), `<style nonce="`+nonce+`">`) || strings.Contains(rec.Body.String(), "rubrel-nonce-") {
			t.Errorf("the page carries the request's nonce %q: %s", nonce, rec.Body)
		}
	}
	if n1, n2 := first.Header().Get("Content-Security-Policy"), second.Header().Get("Content-Security-Policy"); n1 == n2 {
		t.Error("a nonce is never reused")
	}
	if rec := get(site, http.MethodHead, "/blog/hello"); rec.Code != 200 || rec.Header().Get("X-Rubrel-Cache") != "hit" {
		t.Errorf("HEAD: %d %v", rec.Code, rec.Header())
	}
}

func TestOnlyPublicSuccessfulPagesAreCached(t *testing.T) {
	calls, engine := counting(Page{})
	site, _ := cachedSite(t, engine)
	get(site, http.MethodGet, "/nowhere")
	get(site, http.MethodGet, "/nowhere")
	if site.Cache.(*pagecache.Cache).Stats().Items != 0 {
		t.Error("a 404 is not cached")
	}
	preview := &Site{Builder: site.Builder, Engine: engine, Mode: Preview, Cache: site.Cache}
	get(preview, http.MethodGet, "/blog/hello")
	get(preview, http.MethodGet, "/blog/hello")
	if calls.Load() != 4 || site.Cache.(*pagecache.Cache).Stats().Items != 0 { // two 404s, two previews
		t.Errorf("previews are never shared: %d renders, %+v", calls.Load(), site.Cache.(*pagecache.Cache).Stats())
	}
	get(site, http.MethodGet, "/blog/"+strings.Repeat("a", maxCachedPath))
	if site.Cache.(*pagecache.Cache).Stats().Items != 0 {
		t.Error("a path too long to be a page is not a key")
	}
}

func TestPurgeByTagRendersAgain(t *testing.T) {
	calls, engine := counting(Page{})
	site, _ := cachedSite(t, engine)
	get(site, http.MethodGet, "/blog/hello")
	get(site, http.MethodGet, "/blog/note")
	if site.Cache.Purge("entry:a1") != 1 {
		t.Fatal("the entry's page is tagged")
	}
	get(site, http.MethodGet, "/blog/hello")
	get(site, http.MethodGet, "/blog/note")
	if calls.Load() != 3 {
		t.Errorf("%d renders: only the purged page renders again", calls.Load())
	}
}

func TestStalePagesStayUpWhenTheRendererIsDown(t *testing.T) {
	var down atomic.Bool
	engine := EngineFunc(func(_ context.Context, v View) (Page, error) {
		if down.Load() {
			return Page{}, ErrUnavailable
		}
		return Page{Body: []byte("<p>" + v.Entry.Slug + "</p>")}, nil
	})
	site, clock := cachedSite(t, engine)
	get(site, http.MethodGet, "/blog/hello")
	down.Store(true)
	clock.now = clock.now.Add(10 * time.Minute) // past the soft TTL
	rec := get(site, http.MethodGet, "/blog/hello")
	if rec.Code != 200 || rec.Header().Get("X-Rubrel-Cache") != "stale" || !strings.Contains(rec.Body.String(), "<p>hello</p>") {
		t.Fatalf("stale copy: %d %v", rec.Code, rec.Header())
	}
	if rec := get(site, http.MethodGet, "/blog/note"); rec.Code != 503 || rec.Header().Get("Retry-After") != "5" || !strings.Contains(rec.Body.String(), "try again") {
		t.Errorf("an uncached page gets the clear 503: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	site.Cache.Purge("entry:a1") // a purge always removes the item: stale means old, not wrong
	if rec := get(site, http.MethodGet, "/blog/hello"); rec.Code != 503 {
		t.Errorf("after a purge: %d", rec.Code)
	}
	clock.now = clock.now.Add(2 * time.Hour)
	down.Store(false)
	if rec := get(site, http.MethodGet, "/blog/hello"); rec.Code != 200 || rec.Header().Get("X-Rubrel-Cache") != "miss" {
		t.Errorf("recovered: %d %v", rec.Code, rec.Header())
	}
}

func TestAStalePageIsRefreshedInTheBackground(t *testing.T) {
	var version atomic.Int32
	engine := EngineFunc(func(context.Context, View) (Page, error) {
		return Page{Body: []byte("<p>v" + string(rune('0'+version.Add(1))) + "</p>")}, nil
	})
	site, clock := cachedSite(t, engine)
	get(site, http.MethodGet, "/blog/hello")
	clock.now = clock.now.Add(2 * time.Minute)
	if rec := get(site, http.MethodGet, "/blog/hello"); !strings.Contains(rec.Body.String(), "v1") || rec.Header().Get("X-Rubrel-Cache") != "stale" {
		t.Errorf("served stale: %s", rec.Body)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		// Several requests may start refreshes while it runs, so any version after the first will do.
		if rec := get(site, http.MethodGet, "/blog/hello"); !strings.Contains(rec.Body.String(), "v1") && rec.Header().Get("X-Rubrel-Cache") == "hit" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the refresh never landed")
}

func TestARefreshThatFindsTheEntryGoneDropsTheStalePage(t *testing.T) {
	site, clock := cachedSite(t, EngineFunc(func(_ context.Context, v View) (Page, error) { return Page{Body: []byte("<p>ok</p>")}, nil }))
	get(site, http.MethodGet, "/blog/hello")
	site.Builder.Content.(*fakeContent).entries[0].Status = "draft" // unpublished without a purge
	clock.now = clock.now.Add(2 * time.Minute)
	get(site, http.MethodGet, "/blog/hello") // stale, refreshes
	deadline := time.Now().Add(5 * time.Second)
	for site.Cache.(*pagecache.Cache).Stats().Items != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the stale page stayed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestAPopularPageRendersOnce(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	engine := EngineFunc(func(_ context.Context, v View) (Page, error) {
		calls.Add(1)
		<-release
		return Page{Body: []byte("<p>x</p>")}, nil
	})
	site, _ := cachedSite(t, engine)
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rec := get(site, http.MethodGet, "/blog/hello"); rec.Code != 200 {
				t.Errorf("%d", rec.Code)
			}
		}()
	}
	time.Sleep(150 * time.Millisecond)
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Errorf("%d renders for one page", calls.Load())
	}
}

func TestMarkdownAndHTMLAreCachedApart(t *testing.T) {
	calls, engine := counting(Page{})
	site, _ := cachedSite(t, engine)
	reg, _ := blocks.Core()
	site.Markdown = &markdown.Writer{Blocks: reg}
	html := get(site, http.MethodGet, "/blog/hello")
	md := getAccept(site, "/blog/hello", "text/markdown")
	md2 := getAccept(site, "/blog/hello", "text/markdown")
	if calls.Load() != 1 || !strings.HasPrefix(html.Header().Get("Content-Type"), "text/html") ||
		md.Header().Get("Content-Type") != markdownType || md2.Header().Get("X-Rubrel-Cache") != "hit" || strings.Contains(md.Body.String(), "<p>") {
		t.Errorf("%d renders, %v / %v", calls.Load(), html.Header(), md.Header())
	}
}

func TestACacheFailureThatIsNotAnOutageIsAnError(t *testing.T) {
	site, _ := cachedSite(t, EngineFunc(func(context.Context, View) (Page, error) { return Page{}, errors.New("bug") }))
	if rec := get(site, http.MethodGet, "/blog/hello"); rec.Code != 500 || site.Cache.(*pagecache.Cache).Stats().Items != 0 {
		t.Errorf("%d %+v", rec.Code, site.Cache.(*pagecache.Cache).Stats())
	}
}

// Spec: ADR-0012, ADR-0039. Reading many stale pages at once must not fill the renderer's queue.
func TestStalePagesAreRefreshedOneAtATime(t *testing.T) {
	var block atomic.Bool
	var rendering, most atomic.Int32
	release := make(chan struct{})
	engine := EngineFunc(func(context.Context, View) (Page, error) {
		if block.Load() {
			now := rendering.Add(1)
			most.Store(max(most.Load(), now))
			<-release
			rendering.Add(-1)
		}
		return Page{Body: []byte("<p>x</p>")}, nil
	})
	site, clock := cachedSite(t, engine)
	site.Deadline = time.Minute
	paths := []string{"/blog/hello", "/blog/note"}
	for _, path := range paths {
		get(site, http.MethodGet, path)
	}
	clock.now = clock.now.Add(2 * time.Minute)
	block.Store(true)
	for range 20 {
		for _, path := range paths {
			if rec := get(site, http.MethodGet, path); rec.Header().Get("X-Rubrel-Cache") != "stale" {
				t.Fatalf("%s: %v", path, rec.Header())
			}
		}
	}
	// Give the refreshes that were started the time to reach the engine.
	time.Sleep(200 * time.Millisecond)
	close(release)
	if got := most.Load(); got != 1 {
		t.Errorf("%d renders at once for stale pages, want 1", got)
	}
}

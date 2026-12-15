package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/server"
	"github.com/rubrel/rubrel/core/shared/sharedtest"
)

// Spec: ADR 0083, ADR 0018: instances that share a Valkey share their limits and their page cache, and
// behind trusted proxies a client is the address the proxy saw.

type instance struct {
	cfg     server.Config
	handler http.Handler
}

// twoInstances assembles two servers on one database and one Valkey, as two containers would be.
func twoInstances(t *testing.T, extra map[string]string) (a, b instance) {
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
	vars := map[string]string{
		themeDirEnv: theme, engineEnv: "templ", siteURLEnv: "https://site.example",
		valkeyURLEnv: sharedtest.URL(t), trustedProxiesEnv: "10.0.0.0/8",
	}
	for k, v := range extra {
		vars[k] = v
	}
	make := func() instance {
		cfg, closeAll, err := assemble(ctx, env(vars), db, "", true)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(closeAll)
		return instance{cfg, server.Handler(cfg)}
	}
	return make(), make()
}

func (i instance) get(path, from string, forwarded ...string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "http://forged.example"+path, nil)
	r.RemoteAddr = from
	r.Header.Set("Accept", "text/html")
	for _, f := range forwarded {
		r.Header.Add("X-Forwarded-For", f)
	}
	i.handler.ServeHTTP(rec, r)
	return rec
}

// client returns an address nobody else uses: the limits live in a server that tests share.
func client(t *testing.T) string {
	t.Helper()
	n := strings.ToLower(sharedtest.Name())
	var a, b int
	for i, c := range n[:8] {
		if i < 4 {
			a = a*31 + int(c)
		} else {
			b = b*31 + int(c)
		}
	}
	return fmt.Sprintf("198.18.%d.%d", a%256, b%256)
}

func TestInstancesShareTheSearchLimitAndTrustedProxiesSetTheClient(t *testing.T) {
	a, b := twoInstances(t, map[string]string{searchRateEnv: "3"}) // a burst of three
	visitor, proxy := client(t), "10.1.2.3:4000"
	// The limit is the visitor's, wherever the proxy sends them: three searches on either instance...
	for i, on := range []instance{a, b, a} {
		if rec := on.get("/search?q=a", proxy, visitor); rec.Code != http.StatusOK {
			t.Fatalf("search %d: %d", i+1, rec.Code)
		}
	}
	// ... and the fourth is refused by the one that has not seen the others.
	if rec := b.get("/search?q=a", proxy, visitor); rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("fourth search on the other instance: %d %v", rec.Code, rec.Header())
	}
	// Another visitor behind the same proxy has a budget of their own.
	if rec := b.get("/search?q=a", proxy, client(t)); rec.Code == http.StatusTooManyRequests {
		t.Fatal("visitors behind one proxy share a budget")
	}
	// Writing the header does not make a visitor another one: the proxy appends the address it saw, and
	// what the visitor wrote stays to its left.
	if rec := a.get("/search?q=a", proxy, "203.0.113.77, "+visitor); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("a made-up address gave the visitor a new budget: %d", rec.Code)
	}
	// Nor does a connection that is no proxy: its header is ignored, its own address counts.
	direct := client(t) + ":5000"
	for range 3 {
		a.get("/search?q=a", direct, "203.0.113.78")
	}
	if rec := b.get("/search?q=a", direct, "203.0.113.79"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("a forged header gave a direct client a new budget: %d", rec.Code)
	}
}

func TestInstancesShareThePageCache(t *testing.T) {
	a, b := twoInstances(t, nil)
	ctx := t.Context()
	if _, err := a.cfg.Content.CreateCollection(ctx, content.Collection{Handle: "journal", Name: "Journal", URLPattern: "/journal/{slug}", Sort: content.SortByDate}, json.RawMessage(`{"type": "object"}`)); err != nil {
		t.Fatal(err)
	}
	slug := "shared-" + strings.ToLower(sharedtest.Name())[:8]
	entry := publishEntry(t, a.cfg, "journal", slug, `{"title": "First title"}`)
	path := "/journal/" + slug

	from := client(t) + ":1"
	if rec := a.get(path, from); rec.Code != http.StatusOK || rec.Header().Get("X-Rubrel-Cache") != "miss" || !strings.Contains(rec.Body.String(), "First title") {
		t.Fatalf("first request: %d %v", rec.Code, rec.Header())
	}
	// The page one instance rendered is the other's cache hit.
	if rec := b.get(path, from); rec.Header().Get("X-Rubrel-Cache") != "hit" || !strings.Contains(rec.Body.String(), "First title") {
		t.Fatalf("the other instance: %v", rec.Header())
	}
	// A write on the other instance purges it for both.
	if _, err := b.cfg.Content.UpdateEntry(ctx, content.Entry{Collection: "journal", ID: entry.ID, Slug: slug, Data: json.RawMessage(`{"title": "Second title"}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.cfg.Content.Publish(ctx, "journal", entry.ID, content.Transition{}); err != nil {
		t.Fatal(err)
	}
	if rec := a.get(path, from); !strings.Contains(rec.Body.String(), "Second title") || strings.Contains(rec.Body.String(), "First title") {
		t.Fatalf("a stale page after a write on the other instance: %v %s", rec.Header(), rec.Body)
	}
	// Valkey is part of what /ready reports.
	if rec := a.get("/ready", from); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"valkey":"ok"`) {
		t.Fatalf("/ready: %d %s", rec.Code, rec.Body)
	}
}

func TestSharingConfiguration(t *testing.T) {
	ctx := t.Context()
	for name, vars := range map[string]map[string]string{
		"not a URL":            {valkeyURLEnv: "nope"},
		"nobody listens":       {valkeyURLEnv: "valkey://127.0.0.1:1"},
		"a path is no proxy":   {trustedProxiesEnv: "private"},
		"a bad network":        {trustedProxiesEnv: "10.0.0.0/40"},
		"a password stays out": {valkeyURLEnv: "valkey://user:" + "hunter2" + "@127.0.0.1:1"},
	} {
		db, err := openDatabase(ctx, env(map[string]string{databaseURLEnv: testDatabaseURL(t)}))
		if err != nil {
			t.Fatal(err)
		}
		_, closeAll, err := assemble(ctx, env(vars), db, "", true)
		db.Close()
		if err == nil {
			closeAll()
			t.Errorf("%s: no error", name)
			continue
		}
		if strings.Contains(err.Error(), "hunter2") || !strings.Contains(err.Error(), "RUBREL_") {
			t.Errorf("%s: %q does not name the variable, or shows a secret", name, err)
		}
	}

	// Without Valkey, nothing is added to /ready, and everything is in memory.
	state, err := openSharing(ctx, env(nil))
	if err != nil || state.conn != nil || len(state.checks(nil)) != 0 {
		t.Fatalf("%+v %v", state, err)
	}
	state.close()

	// A Valkey that goes away makes the instance degraded, not down.
	conn := sharedtest.Open(t)
	state = &sharing{conn: conn}
	check := state.checks(map[string]func(ctx context.Context) string{"renderer": func(context.Context) string { return "ok" }})
	if check["valkey"](ctx) != "ok" || check["renderer"](ctx) != "ok" {
		t.Fatal("checks")
	}
	conn.Close()
	if got := check["valkey"](ctx); got != "degraded" {
		t.Fatalf("a closed connection is %q", got)
	}
}

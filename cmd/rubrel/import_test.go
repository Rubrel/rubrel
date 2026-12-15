package main

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/seo"
	"github.com/rubrel/rubrel/core/server"
	"github.com/rubrel/rubrel/core/wpimport"
)

// ADR 0084: an administrator uploads an export and imports it as drafts, through the media service and the
// guarded client; the old addresses lead to the new ones.
func TestWordPressImportEndToEnd(t *testing.T) {
	databaseURL := testDatabaseURL(t)
	db, err := postgres.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	old := oldSite(t)
	export, err := os.ReadFile("../../core/wpimport/testdata/export.xml")
	if err != nil {
		t.Fatal(err)
	}
	// The fixture's site is a made-up host: its files are the test server's.
	export = bytes.ReplaceAll(export, []byte("https://old.example.org"), []byte(old.URL))
	export = bytes.ReplaceAll(export, []byte("old.example.org"), []byte("127.0.0.1"))
	u, _ := url.Parse(old.URL)

	vars := map[string]string{outbound.NetworksEnv: "127.0.0.1/32", outbound.PortsEnv: u.Port(), mediaDirEnv: t.TempDir(), importDirEnv: t.TempDir()}
	cfg, closeSite, err := assemble(t.Context(), env(vars), db, "key", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeSite)
	site := httptest.NewServer(server.Handler(cfg))
	t.Cleanup(site.Close)
	var printed bytes.Buffer
	if err := createAdmin(t.Context(), []string{"import@example.com"}, env(map[string]string{databaseURLEnv: databaseURL}), &printed); err != nil {
		t.Fatal(err)
	}
	p := &person{t: t, url: site.URL, token: strings.TrimSpace(printed.String())}
	p.signInWithoutTheme()
	p.importsWork(cfg, string(export))
}

// oldSite serves two pictures, as the old WordPress site's uploads.
func oldSite(t *testing.T) *httptest.Server {
	t.Helper()
	picture := func(encode func(*bytes.Buffer, image.Image) error) []byte {
		var b bytes.Buffer
		if err := encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 6))); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	jpg := picture(func(b *bytes.Buffer, i image.Image) error { return jpeg.Encode(b, i, nil) })
	pg := picture(func(b *bytes.Buffer, i image.Image) error { return png.Encode(b, i) })
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "garden.jpg"):
			_, _ = w.Write(jpg)
		case strings.HasSuffix(r.URL.Path, "shed.png"):
			_, _ = w.Write(pg)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(old.Close)
	return old
}

// waitForRun polls a run until it ends.
func (p *person) waitForRun(id string) map[string]any {
	p.t.Helper()
	for range 200 {
		run := p.admin(http.MethodGet, "/admin/import/runs/"+id, "", http.StatusOK)
		if run["status"] != wpimport.Running {
			return run
		}
		time.Sleep(50 * time.Millisecond)
	}
	p.t.Fatal("the run does not end")
	return nil
}

// onlyDrafts: a collection holds n entries, and each is a draft.
func (p *person) onlyDrafts(collection string, n int) {
	p.t.Helper()
	list := p.admin(http.MethodGet, "/collections/"+collection+"/entries", "", http.StatusOK)["entries"].([]any)
	if len(list) != n {
		p.t.Fatalf("%d entries in %s, want %d", len(list), collection, n)
	}
	for _, e := range list {
		if e.(map[string]any)["status"] != "draft" {
			p.t.Errorf("an imported entry is %v", e.(map[string]any)["status"])
		}
	}
}

func (p *person) importsWork(cfg server.Config, export string) {
	t := p.t
	if view := p.admin(http.MethodGet, "/session", "", http.StatusOK); view["permissions"].(map[string]any)["manage_imports"] != true {
		t.Errorf("session = %v", view["permissions"])
	}
	// Without the CSRF header the upload is refused, like every change.
	if status, _, _ := p.send(http.MethodPost, "/api/v1/admin/import/files", export, map[string]string{"Cookie": p.cookie.Name + "=" + p.cookie.Value}); status != http.StatusForbidden {
		t.Errorf("an upload without the CSRF header = %d", status)
	}
	file := p.upload(export)
	start := func(dry bool) map[string]any {
		body := `{"kind":"wxr","file":"` + file + `","create_collections":true,"dry_run":` + strconv.FormatBool(dry) + `}`
		return p.waitForRun(p.admin(http.MethodPost, "/admin/import/runs", body, http.StatusOK)["id"].(string))
	}
	if done := start(true); done["status"] != wpimport.Done || done["dry_run"] != true {
		t.Fatalf("dry run = %v", done)
	}
	if got := p.admin(http.MethodGet, "/collections", "", http.StatusOK); len(got["collections"].([]any)) != 0 {
		t.Errorf("a dry run made collections: %v", got)
	}
	if done := start(false); done["status"] != wpimport.Done {
		t.Fatalf("run = %v", done)
	}
	p.onlyDrafts("posts", 2)
	if got := p.admin(http.MethodGet, "/assets", "", http.StatusOK); len(got["assets"].([]any)) != 2 {
		t.Errorf("assets = %v", got)
	}
	// The old address leads to the new one, though the draft is not published: the redirect itself exists.
	if redirects, err := cfg.SEO.Redirects(t.Context()); err != nil || len(redirects) == 0 {
		t.Errorf("redirects = %v, %v", redirects, err)
	}
	if start(false)["status"] != wpimport.Done {
		t.Error("the second run failed")
	}
	p.onlyDrafts("posts", 2)
	if runs := p.admin(http.MethodGet, "/admin/import/runs", "", http.StatusOK); len(runs["runs"].([]any)) != 3 || runs["limits"] == nil {
		t.Errorf("runs = %v", runs)
	}
	p.admin(http.MethodPost, "/admin/import/runs", `{"kind":"wxr","file":"nothing"}`, http.StatusUnprocessableEntity)
}

func (p *person) upload(body string) string {
	p.t.Helper()
	status, out, _ := p.send(http.MethodPost, "/api/v1/admin/import/files", body, map[string]string{
		"Cookie": p.cookie.Name + "=" + p.cookie.Value, "X-CSRF-Token": p.csrf, "Content-Type": "application/xml",
	})
	if status != http.StatusOK {
		p.t.Fatalf("upload = %d %s", status, p.lastRaw)
	}
	return out["file"].(string)
}

func TestImportConfiguration(t *testing.T) {
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	if _, err := newImport(db, env(map[string]string{outbound.NetworksEnv: "10.0.0.0"})); err == nil {
		t.Error("a bad network was accepted")
	}
	svc, err := newImport(db, env(nil))
	if err != nil || svc.Uploads.Dir == "" {
		t.Fatalf("newImport() = %+v, %v", svc, err)
	}
}

// The SEO service refuses what the site answers itself and what would chain; the import hears it as a
// refusal of one redirect, not as a failure.
func TestImportedRedirects(t *testing.T) {
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	r := redirectsOf{&seo.Service{Store: postgres.NewSEO(db)}}
	if err := r.AddRedirect(t.Context(), "/old/", "/new"); err != nil {
		t.Fatal(err)
	}
	if err := r.AddRedirect(t.Context(), "/new", "/newer"); !errors.Is(err, wpimport.ErrRedirectRefused) {
		t.Errorf("a chain = %v", err)
	}
	if err := r.AddRedirect(t.Context(), "not a path", "/x"); !errors.Is(err, wpimport.ErrRedirectRefused) {
		t.Errorf("a bad path = %v", err)
	}
	db.Close()
	if err := r.AddRedirect(t.Context(), "/a", "/b"); err == nil || errors.Is(err, wpimport.ErrRedirectRefused) {
		t.Errorf("a closed database = %v", err)
	}
}

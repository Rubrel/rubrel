package main

import (
	"context"
	"fmt"
	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/server"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/render/react"
)

// Serving the theme's pages (rendering plan, milestone 6, ADR 0038): which engine, in which mode,
// from the environment.

type noContent struct{}

func (noContent) Collections(context.Context) ([]content.Collection, error) { return nil, nil }
func (noContent) Entries(context.Context, string, content.QueryParams) (content.Page, error) {
	return content.Page{}, nil
}

func themeDir(t *testing.T, manifest string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "theme.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

const reactTheme = `{"name": "demo", "version": "0.1.0", "engine": "react", "templates": {"home": {}}}`

func TestSiteHandlerFromTheEnvironment(t *testing.T) {
	headless := themeDir(t, `{"name": "front", "version": "1.0.0", "engine": "headless"}`)
	react := themeDir(t, reactTheme)
	cases := map[string]struct {
		vars        map[string]string
		development bool
		site        bool
		err         string
	}{
		"no theme":               {map[string]string{}, false, false, ""},
		"engine without theme":   {map[string]string{engineEnv: "debug"}, true, false, "needs " + themeDirEnv},
		"headless":               {map[string]string{themeDirEnv: headless}, false, true, ""},
		"react without a bundle": {map[string]string{themeDirEnv: react}, false, false, "server bundle"},
		"debug in development":   {map[string]string{themeDirEnv: react, engineEnv: "debug"}, true, true, ""},
		"debug in production":    {map[string]string{themeDirEnv: react, engineEnv: "debug"}, false, false, "debug in local development"},
		"unknown engine":         {map[string]string{themeDirEnv: react, engineEnv: "php"}, true, false, "not \"php\""},
		"missing manifest":       {map[string]string{themeDirEnv: t.TempDir()}, false, false, "theme manifest"},
		"invalid manifest":       {map[string]string{themeDirEnv: themeDir(t, `{}`)}, false, false, "theme.json: /"},
	}
	for name, c := range cases {
		s, err := siteHandler(t.Context(), env(c.vars), c.development, noContent{}, nil)
		if (s.handler != nil) != c.site || (c.err == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%s: handler %v, error %v", name, s.handler != nil, err)
		}
	}
}

func TestDebugSiteShowsTheHomeTemplate(t *testing.T) {
	s, err := siteHandler(t.Context(), env(map[string]string{themeDirEnv: themeDir(t, reactTheme), engineEnv: "debug"}), true, noContent{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Rendered by the debug engine") || rec.Header().Get("X-Robots-Tag") != "noindex" {
		t.Errorf("%d %v %s", rec.Code, rec.Header(), rec.Body)
	}
}

// serve refuses a theme it cannot render before it listens.
func TestServeRefusesAnUnavailableEngine(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	vars := map[string]string{databaseURLEnv: testDatabaseURL(t), addrEnv: "127.0.0.1:0", themeDirEnv: themeDir(t, reactTheme)}
	if err := run(ctx, nil, env(vars), nil); err == nil || !strings.Contains(err.Error(), "server bundle") {
		t.Fatalf("serve = %v", err)
	}
}

// The theme's block schemas are read at startup: a broken one stops the server before it listens.
func TestSiteHandlerReadsTheThemeBlocks(t *testing.T) {
	dir := themeDir(t, `{"name": "front", "version": "1.0.0", "engine": "headless", "blocks": "blocks"}`)
	if err := os.Mkdir(filepath.Join(dir, "blocks"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := siteHandler(t.Context(), env(map[string]string{themeDirEnv: dir}), false, noContent{}, nil); err != nil {
		t.Fatalf("empty blocks folder: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "blocks", "x.schema.json"), []byte(`{"x-rubrel": {}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := siteHandler(t.Context(), env(map[string]string{themeDirEnv: dir}), false, noContent{}, nil); err == nil || !strings.Contains(err.Error(), "theme front: blocks/x.schema.json") {
		t.Fatalf("broken schema: %v", err)
	}
}

func TestIntEnv(t *testing.T) {
	for value, want := range map[string]int{"": 0, "1": 1, "1000": 1000} {
		if got, err := intEnv(env(map[string]string{"X": value}), "X"); err != nil || got != want {
			t.Errorf("%q: %d %v", value, got, err)
		}
	}
	for _, value := range []string{"0", "-1", "1001", "two", "1.5"} {
		if _, err := intEnv(env(map[string]string{"X": value}), "X"); err == nil || !strings.Contains(err.Error(), "from 1 to 1000") {
			t.Errorf("%q: %v", value, err)
		}
	}
}

// fixtureTheme is a react theme folder whose server bundle is the supervisor's fixture renderer.
func fixtureTheme(t *testing.T) string {
	t.Helper()
	dir := themeDir(t, `{"name": "fixture", "version": "1.0.0", "engine": "react", "templates": {"home": {}}}`)
	if err := os.MkdirAll(filepath.Join(dir, "server"), 0o750); err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile("../../core/render/react/testdata/renderer.cjs")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "server", "renderer.cjs"), fixture, 0o600); err != nil { //nolint:gosec // G703: a test's own temporary folder
		t.Fatal(err)
	}
	return dir
}

func usableNode(t *testing.T) string {
	t.Helper()
	node, err := react.FindNode("")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("Node is required in CI: %v", err)
		}
		t.Skipf("no usable Node: %v", err)
	}
	return node
}

// A react theme starts its Node pool at startup (ADR 0039); the fixture renderer stands in for a bundle.
func TestReactThemeStartsItsPool(t *testing.T) {
	node, dir := usableNode(t), fixtureTheme(t)
	vars := map[string]string{themeDirEnv: dir, nodeEnv: node, processesEnv: "1", queueEnv: "2"}
	s, err := siteHandler(t.Context(), env(vars), false, noContent{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	if s.handler == nil || s.checks["renderer"] == nil || s.checks["renderer"](t.Context()) != "ok" {
		t.Fatalf("a site with a healthy renderer check: %+v", s)
	}
}

func TestReactThemeRefusesBadSettings(t *testing.T) {
	node, dir := usableNode(t), fixtureTheme(t)
	for name, bad := range map[string]map[string]string{
		"processes": {processesEnv: "zero"},
		"queue":     {queueEnv: "zero"},
		"node":      {nodeEnv: "/does/not/exist/node"},
	} {
		v := map[string]string{themeDirEnv: dir, nodeEnv: node}
		maps.Copy(v, bad)
		if _, err := siteHandler(t.Context(), env(v), false, noContent{}, nil); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// A theme renders with its compiled-in templ version, without Node (ADR 0007).
func TestTemplThemesRenderWithoutNode(t *testing.T) {
	const demo = `{"name": "demo", "version": "0.1.0", "engine": "%s", "templates": {"home": {}, "404": {}}}`
	for name, c := range map[string]struct {
		manifest string
		vars     map[string]string
		err      string
	}{
		"manifest says templ":       {fmt.Sprintf(demo, "templ"), nil, ""},
		"override on a react theme": {fmt.Sprintf(demo, "react"), map[string]string{engineEnv: "templ"}, ""},
		"no such templ theme":       {`{"name": "other", "version": "1.0.0", "engine": "templ", "templates": {"home": {}}}`, nil, "no templ version"},
		"version mismatch":          {`{"name": "demo", "version": "9.9.9", "engine": "templ", "templates": {"home": {}}}`, nil, "9.9.9"},
	} {
		vars := map[string]string{themeDirEnv: themeDir(t, c.manifest)}
		maps.Copy(vars, c.vars)
		s, err := siteHandler(t.Context(), env(vars), false, noContent{}, nil)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		rec := httptest.NewRecorder()
		s.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<h1>Rubrel</h1>") || !strings.Contains(rec.Body.String(), "<title>Rubrel</title>") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}

// The device preview is wired for a theme with an engine, and links work for a headless one (ADR 0041).
func TestAttachPreview(t *testing.T) {
	var cfg server.Config
	attachPreview(&cfg, site{}, "key")
	if cfg.Preview != nil || cfg.Previews != nil {
		t.Error("no theme, no preview")
	}
	builder := &render.Builder{Manifest: &render.Manifest{Name: "front", Version: "1", Engine: render.EngineHeadless, Preview: "https://f.test/p?t={token}&p={path}",
		Templates: map[string]render.Template{"entry": {}}}, Content: noContent{}}
	s := site{previewer: &render.Previewer{Builder: builder}}
	attachPreview(&cfg, s, "key")
	if cfg.Preview != nil || cfg.Previews == nil {
		t.Fatal("a headless theme has links but no preview page")
	}
	engine := &render.PreviewHandler{Site: &render.Site{Builder: builder}}
	s.preview = engine
	attachPreview(&cfg, s, "")
	if cfg.Preview == nil || engine.Signer == nil {
		t.Error("an engine theme serves its preview pages")
	}
}

// The theme's style file is loaded at startup (ADR 0042, ADR 0043): the API is checked against it, the
// pages link its stylesheet, which is served under its hashed URL, and a file with a mistake stops the
// server before it listens.
const demoThemeDir = "../../themes/demo"

func demoSite(t *testing.T) site {
	t.Helper()
	s, err := siteHandler(t.Context(), env(map[string]string{themeDirEnv: demoThemeDir, engineEnv: "templ"}), false, noContent{}, nil)
	if err != nil || s.styles == nil {
		t.Fatalf("%v %v", s.styles, err)
	}
	return s
}

func TestTheThemesStylesAreLoadedAtStartup(t *testing.T) {
	s := demoSite(t)
	cfg := server.Config{Authorizer: api.AllowAll{}, Site: s.handler}
	attachStyles(&cfg, s)
	if cfg.Styles != s.styles.Config {
		t.Fatal("the API checks writes against the theme's styles")
	}
	h := server.Handler(cfg)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	sheet := s.styles.Sheet.URL()
	if rec := get(sheet); rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" ||
		!strings.Contains(rec.Body.String(), "@layer rubrel.theme") {
		t.Errorf("the stylesheet: %d %v", rec.Code, rec.Header())
	}
	if rec := get(strings.Replace(sheet, "styles.", "styles.0", 1)); rec.Code != http.StatusNotFound || strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("a hash that is not the stylesheet's is no stylesheet: %d %v", rec.Code, rec.Header())
	}
	if rec := get("/"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<link rel="stylesheet" href="`+sheet+`">`) ||
		!strings.Contains(rec.Header().Get("Content-Security-Policy"), "style-src 'self' 'nonce-") {
		t.Errorf("the page links the stylesheet: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	if rec := get("/api/v1/theme/styles"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"stylesheet":"`+sheet+`"`) {
		t.Errorf("headless clients read the styles: %d %s", rec.Code, rec.Body)
	}
	var plain server.Config
	attachStyles(&plain, site{})
	if plain.Styles != nil {
		t.Error("a theme without styles leaves the guard off")
	}
}

func TestAThemeWithAnInvalidStyleFileDoesNotStart(t *testing.T) {
	dir := themeDir(t, `{"name": "front", "version": "1.0.0", "engine": "headless", "styles": "styles.json"}`)
	if _, err := siteHandler(t.Context(), env(map[string]string{themeDirEnv: dir}), false, noContent{}, nil); err == nil || !strings.Contains(err.Error(), "styles.json") {
		t.Errorf("a missing style file: %v", err)
	}
	bad := `{"version": 1, "layout": {"content": "40rem", "wide": "70rem"}, "tokens": {"spacing": {"space-4": "1rem; color: red"}, "color": {"ink": "#111"}}}`
	if err := os.WriteFile(filepath.Join(dir, "styles.json"), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := siteHandler(t.Context(), env(map[string]string{themeDirEnv: dir}), false, noContent{}, nil)
	if err == nil || !strings.Contains(err.Error(), "theme front") || !strings.Contains(err.Error(), "styles.json: /tokens/spacing/space-4") {
		t.Errorf("the message names the theme, the file and the path: %v", err)
	}
}

// Needs PostgreSQL: serve opens the database first.
func TestServeRefusesAThemeWithAnInvalidStyleFile(t *testing.T) {
	dir := themeDir(t, `{"name": "front", "version": "1.0.0", "engine": "headless", "styles": "styles.json"}`)
	if err := os.WriteFile(filepath.Join(dir, "styles.json"), []byte(`{"version": 7}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	vars := map[string]string{databaseURLEnv: testDatabaseURL(t), addrEnv: "127.0.0.1:0", themeDirEnv: dir}
	if err := run(ctx, nil, env(vars), nil); err == nil || !strings.Contains(err.Error(), "theme front: styles.json") {
		t.Errorf("serve refuses the theme before it listens: %v", err)
	}
}

// The theme's declared files are read at startup, from the theme folder only (ADR 0047).
func TestSiteHandlerServesTheThemeFiles(t *testing.T) {
	manifest := `{"name": "front", "version": "1.0.0", "engine": "headless", "stylesheets": ["theme.css"]}`
	dir := themeDir(t, manifest)
	start := func() error {
		_, err := siteHandler(t.Context(), env(map[string]string{themeDirEnv: dir}), false, noContent{}, nil)
		return err
	}
	if err := start(); err == nil || !strings.Contains(err.Error(), "theme front: theme.css") {
		t.Fatalf("missing: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "outside.css")
	if err := os.WriteFile(outside, []byte("a{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "theme.css")); err != nil {
		t.Fatal(err)
	}
	if err := start(); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("link out of the theme: %v", err)
	}
	if _, err := themeAssets(filepath.Join(dir, "nowhere"), &render.Manifest{}); err == nil {
		t.Fatal("a missing theme folder was accepted")
	}
}

// Go writes the head, so both engines' pages link the demo theme's stylesheets, and the files they
// link are served (ADR 0047).
func TestBothEnginesLinkTheThemeStylesheets(t *testing.T) {
	for _, engine := range []string{"", "templ"} {
		s, err := siteHandler(t.Context(), env(map[string]string{themeDirEnv: "../../themes/demo", engineEnv: engine}), false, noContent{}, nil)
		if err != nil {
			t.Fatalf("%q: %v", engine, err)
		}
		t.Cleanup(s.close)
		page := httptest.NewRecorder()
		s.handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/", nil))
		links := stylesheetLink.FindAllStringSubmatch(page.Body.String(), -1)
		if page.Code != http.StatusOK || len(links) != 5 {
			t.Fatalf("%q: %d %s", engine, page.Code, page.Body)
		}
		for i, name := range []string{"/styles.", "/fonts.css", "/content.css", "/blocks.css", "/theme.css"} {
			file := httptest.NewRecorder()
			s.handler.ServeHTTP(file, httptest.NewRequest(http.MethodGet, links[i][1], nil))
			if !strings.Contains(links[i][1], name) || file.Code != http.StatusOK || file.Header().Get("Content-Type") != "text/css; charset=utf-8" {
				t.Errorf("%q: %s: %d %v", engine, links[i][1], file.Code, file.Header())
			}
		}
	}
}

var stylesheetLink = regexp.MustCompile(`<link rel="stylesheet" href="([^"]+)">`)

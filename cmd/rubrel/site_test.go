package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/content"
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

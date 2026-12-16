package render

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

// The theme manifest, theme.json (ADR 0038): engine, blocks, style file (ADR 0043) and templates.

func TestDemoManifest(t *testing.T) {
	m := demoManifest(t)
	if m.Engine != EngineReact || m.Styles != "styles.json" || m.Blocks != "blocks" || !m.HasTemplate("404") || m.Ref() != (ThemeRef{"demo", "0.1.0"}) {
		t.Errorf("%+v", m)
	}
}

func manifestProblems(t *testing.T, doc string) string {
	t.Helper()
	_, err := ParseManifest("theme.json", []byte(doc))
	var invalid *ManifestError
	if !errors.As(err, &invalid) {
		t.Fatalf("%s: want a *ManifestError, got %v", doc, err)
	}
	return err.Error()
}

func TestManifestProblemsNameTheirPath(t *testing.T) {
	wants := []struct{ doc, want string }{
		{`{"name": "x", "version": "1.0.0"}`, "theme.json: /engine: engine is required"},
		{`{"name": "x", "version": "1", "engine": "react"}`, "theme.json: /version"},
		{`{"name": "x", "version": "1.0.0", "engine": "php"}`, "theme.json: /engine"},
		{`{"name": "x", "version": "1.0.0", "engine": "react", "styles": "styles.css"}`, "theme.json: /styles"},
		{`{"name": "x", "version": "1.0.0", "engine": "react", "styles": "../other/styles.json"}`, "theme.json: /styles"},
		{`{"name": "x", "version": "1.0.0", "engine": "react", "styles": "a/../../styles.json"}`, "theme.json: /styles: must stay inside the theme folder"},
		{`{"name": "x", "version": "1.0.0", "engine": "react", "blocks": "/etc"}`, "theme.json: /blocks"},
		{`{"name": "x", "version": "1.0.0", "engine": "react", "server": "server/renderer.js"}`, "theme.json: /server"},
		{`{"name": "x", "version": "1.0.0", "engine": "react", "server": "../r.cjs"}`, "theme.json: /server"},
		{`{"name": "x", "version": "1.0.0", "engine": "headless", "server": "server/renderer.cjs"}`, "only a react theme has a server bundle"},
		{`{"name": "x", "version": "1.0.0", "engine": "react", "templates": {"page/x": {}}}`, "theme.json: /templates/page~1x: unknown template"},
		{`{"name": "x", "version": "1.0.0", "engine": "react", "preview": "https://x/p?t={token}"}`, "only a headless theme declares a preview URL"},
		{`{"name": "x", "version": "1.0.0", "engine": "headless", "preview": "https://x/p"}`, "the preview URL must carry {token}"},
		{`{"name": "x", "version": "1.0.0", "engine": "headless", "preview": "http://x/{token}"}`, "theme.json: /preview"},
		{`{"name": "x", "version": "1.0.0", "engine": "react", "templates": {"entry/articles": {"include": ["author"], "menus": ["main"]}}}`, "/templates/entry~1articles/include: include are not available yet"},
	}
	for _, c := range wants {
		if got := manifestProblems(t, c.doc); !strings.Contains(got, c.want) {
			t.Errorf("%s:\n got %s\nwant %s", c.doc, got, c.want)
		}
	}
	// Menus and global content are loaded by handle (F-CONT-07): only their spelling is checked.
	if _, err := ParseManifest("theme.json", []byte(`{"name": "x", "version": "1.0.0", "engine": "react", "templates": {"home": {"menus": ["header"], "globals": ["site"]}}}`)); err != nil {
		t.Error(err)
	}
}

func TestManifestAcceptsAHeadlessTheme(t *testing.T) {
	m, err := ParseManifest("theme.json", []byte(`{"name": "front", "version": "2.0.0-beta.1", "engine": "headless",
		"blocks": "blocks/", "preview": "https://front.example/api/preview?token={token}&path={path}"}`))
	if err != nil || m.Engine != EngineHeadless {
		t.Fatalf("%+v, %v", m, err)
	}
}

func TestLoadManifestNeedsTheFile(t *testing.T) {
	if _, err := LoadManifest(fstest.MapFS{}, "theme.json"); err == nil {
		t.Error("a missing manifest is an error")
	}
	if _, err := ParseManifest("theme.json", []byte("{")); err == nil {
		t.Error("malformed JSON is an error")
	}
}

func TestServerBundlePath(t *testing.T) {
	m, err := ParseManifest("theme.json", []byte(`{"name": "x", "version": "1.0.0", "engine": "react"}`))
	if err != nil || m.ServerBundle() != DefaultServer {
		t.Fatalf("%+v %v", m, err)
	}
	m, err = ParseManifest("theme.json", []byte(`{"name": "x", "version": "1.0.0", "engine": "react", "server": "dist/r.cjs"}`))
	if err != nil || m.ServerBundle() != "dist/r.cjs" {
		t.Fatalf("%+v %v", m, err)
	}
}

func TestManifestErrorNamesTheRoot(t *testing.T) {
	_, err := ParseManifest("theme.json", []byte(`[]`))
	if err == nil || !strings.Contains(err.Error(), "theme.json: /:") {
		t.Errorf("a problem at the root is shown as /: %v", err)
	}
}

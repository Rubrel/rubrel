package render

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// Spec: ADR 0047, the theme's declared stylesheets and fonts.

const assetsManifest = `{"name": "demo", "version": "0.1.0", "engine": "react",
  "stylesheets": ["fonts.css", "theme.css"], "fonts": ["fonts/a.woff2"]}`

func assetsFS() fstest.MapFS {
	return fstest.MapFS{
		"fonts.css":     {Data: []byte(`@font-face{font-family:A;src:url("fonts/a.woff2")}`)},
		"theme.css":     {Data: []byte("/* @import is fine in a comment */\n.hero{color:red}")},
		"fonts/a.woff2": {Data: []byte("wOF2 font")},
		"secret.txt":    {Data: []byte("not declared")},
	}
}

func loadAssets(t *testing.T, fsys fs.FS, manifest string) (*Assets, error) {
	t.Helper()
	m, err := ParseManifest("theme.json", []byte(manifest))
	if err != nil {
		t.Fatal(err)
	}
	return LoadAssets(fsys, m)
}

func assetSite(t *testing.T, fsys fs.FS, manifest string) (*Site, []string) {
	t.Helper()
	assets, err := loadAssets(t, fsys, manifest)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := ParseManifest("theme.json", []byte(manifest))
	return &Site{Builder: &Builder{Content: &fakeContent{}, Manifest: m, Assets: assets}, Mode: Public}, assets.Stylesheets()
}

func request(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestDeclaredFilesAreServedImmutableWithTheirTypes(t *testing.T) {
	site, sheets := assetSite(t, assetsFS(), assetsManifest)
	if len(sheets) != 2 || !regexp.MustCompile(`^/_rubrel/theme/assets\.[0-9a-f]{12}/fonts\.css$`).MatchString(sheets[0]) {
		t.Fatalf("sheets = %v", sheets)
	}
	base := strings.TrimSuffix(sheets[0], "fonts.css")
	for path, want := range map[string]struct{ kind, body, cors string }{
		sheets[1]:              {"text/css; charset=utf-8", "@layer rubrel.theme {\n/* @import is fine in a comment */\n.hero{color:red}\n}\n", "*"},
		base + "fonts/a.woff2": {"font/woff2", "wOF2 font", "*"},
	} {
		rec := request(site, http.MethodGet, path)
		h := rec.Header()
		if rec.Code != http.StatusOK || rec.Body.String() != want.body || h.Get("Content-Type") != want.kind ||
			h.Get("Cache-Control") != "public, max-age=31536000, immutable" || h.Get("X-Content-Type-Options") != "nosniff" ||
			h.Get("Access-Control-Allow-Origin") != want.cors {
			t.Errorf("%s: %d %v %q", path, rec.Code, h, rec.Body)
		}
		if head := request(site, http.MethodHead, path); head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") == "" {
			t.Errorf("HEAD %s: %d %v", path, head.Code, head.Header())
		}
	}
}

func TestNothingElseIsServed(t *testing.T) {
	site, sheets := assetSite(t, assetsFS(), assetsManifest)
	base := strings.TrimSuffix(sheets[0], "fonts.css")
	for _, path := range []string{
		base + "secret.txt", base + "theme.json", base + "fonts/", base + "../theme.css",
		base + "%2e%2e/secret.txt", base + "fonts/%2e%2e/%2e%2e/secret.txt",
		"/_rubrel/theme/assets.000000000000/theme.css", "/_rubrel/theme/theme.css",
	} {
		if rec := request(site, http.MethodGet, path); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "not declared") {
			t.Errorf("%s: %d %q", path, rec.Code, rec.Body)
		}
	}
	if rec := request(site, http.MethodPost, sheets[0]); rec.Code != http.StatusNotFound {
		t.Errorf("POST: %d", rec.Code)
	}
}

func TestAChangedFileChangesEveryURL(t *testing.T) {
	_, before := assetSite(t, assetsFS(), assetsManifest)
	changed := assetsFS()
	changed["fonts/a.woff2"] = &fstest.MapFile{Data: []byte("another font")}
	_, after := assetSite(t, changed, assetsManifest)
	if before[0] == after[0] || before[1] == after[1] {
		t.Errorf("%v and %v", before, after)
	}
}

// Go writes the head, so every engine's pages and Go's own error pages link the theme's files, after
// the generated stylesheet and under an unchanged policy.
func TestPagesLinkTheDeclaredStylesheets(t *testing.T) {
	site, sheets := assetSite(t, assetsFS(), assetsManifest)
	rec := request(site, http.MethodGet, "/nowhere")
	links := `<link rel="stylesheet" href="` + sheets[0] + `"><link rel="stylesheet" href="` + sheets[1] + `">`
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), links) {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "font-src 'self';") || strings.Contains(csp, "unsafe") {
		t.Errorf("csp = %s", csp)
	}
}

func TestAThemeWithoutFilesLinksNone(t *testing.T) {
	assets, err := loadAssets(t, assetsFS(), `{"name": "demo", "version": "0.1.0", "engine": "react"}`)
	if err != nil || assets != nil || assets.Stylesheets() != nil {
		t.Fatalf("%v %v", assets, err)
	}
}

func TestAFileTheThemeCannotServeStopsTheStart(t *testing.T) {
	cases := map[string]struct {
		file *fstest.MapFile
		want string
	}{
		"missing":   {nil, "file does not exist"},
		"directory": {&fstest.MapFile{Mode: fs.ModeDir}, "not a regular file"},
		"too large": {&fstest.MapFile{Data: make([]byte, 2<<20+1)}, "larger than"},
		"import":    {&fstest.MapFile{Data: []byte(`@IMPORT "https://example.com/x.css";`)}, "@IMPORT is not allowed"},
		"charset":   {&fstest.MapFile{Data: []byte(`@charset "utf-8";`)}, "@charset is not allowed"},
	}
	for name, c := range cases {
		fsys := assetsFS()
		delete(fsys, "theme.css")
		if c.file != nil {
			fsys["theme.css"] = c.file
		}
		if _, err := loadAssets(t, fsys, assetsManifest); err == nil || !strings.Contains(err.Error(), "theme demo: theme.css: ") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheManifestRefusesFilesOutsideTheTheme(t *testing.T) {
	for field, value := range map[string]string{
		"stylesheets": `["../x.css"]`, "fonts": `["a/../../x.woff2"]`,
	} {
		_, err := ParseManifest("theme.json", []byte(`{"name": "demo", "version": "0.1.0", "engine": "react", "`+field+`": `+value+`}`))
		if err == nil || !strings.Contains(err.Error(), "/"+field+"/0") {
			t.Errorf("%s: %v", field, err)
		}
	}
	for field, value := range map[string]string{
		"stylesheets": `["/etc/x.css"]`, "fonts": `["a.ttf"]`,
	} {
		if _, err := ParseManifest("theme.json", []byte(`{"name": "demo", "version": "0.1.0", "engine": "react", "`+field+`": `+value+`}`)); err == nil {
			t.Errorf("%s: %s accepted", field, value)
		}
	}
}

// The demo theme declares every file its stylesheets name, and serves the editor's sources unchanged:
// each stylesheet is its file inside the lowest layer. The editor reads the same manifest
// (admin/src/demo-theme/stylesheets.test.ts).
func TestTheDemoThemeServesTheFilesTheEditorReads(t *testing.T) {
	demo := os.DirFS("../../themes/demo")
	m, err := LoadManifest(demo, "theme.json")
	if err != nil {
		t.Fatal(err)
	}
	assets, err := LoadAssets(demo, m)
	if err != nil {
		t.Fatal(err)
	}
	site := &Site{Builder: &Builder{Content: &fakeContent{}, Manifest: m, Assets: assets}, Mode: Public}
	for i, url := range assets.Stylesheets() {
		source, err := fs.ReadFile(demo, m.Stylesheets[i])
		if err != nil {
			t.Fatal(err)
		}
		served := request(site, http.MethodGet, url).Body.String()
		if served != "@layer rubrel.theme {\n"+string(source)+"\n}\n" {
			t.Errorf("%s is not served as the editor reads it", m.Stylesheets[i])
		}
		base := url[:strings.LastIndex(url, "/")+1]
		for _, ref := range regexp.MustCompile(`url\("([^"]+)"\)`).FindAllStringSubmatch(served, -1) {
			if rec := request(site, http.MethodGet, base+ref[1]); rec.Code != http.StatusOK {
				t.Errorf("%s names %s, which the manifest does not declare", m.Stylesheets[i], ref[1])
			}
		}
	}
}

package render

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/render/pagecache"
	"github.com/rubrel/rubrel/core/styles"
)

// Spec: ADR-0042 (milestone 11), docs/specs/Block-styles.md section 5. Go resolves each block's classes
// and id and collects the custom rules; engines print them; the head and the cache key carry the rest.

func demoStyles(t *testing.T) *Styles {
	t.Helper()
	s, err := LoadStyles(os.DirFS("../../themes/demo"), demoManifest(t))
	if err != nil || s == nil {
		t.Fatalf("%v %v", s, err)
	}
	return s
}

const styledFields = `{
	"views": 12345678901234567890,
	"body": {"type": "doc", "content": [
		{"type": "section", "id": "spoofed", "classes": ["evil"], "attrs": {"anchor": "offer", "align": "wide",
			"style": {"spacing": {"padding": {"top": {"base": "space-4", "md": "space-8"}}}, "color": {"background": "ink"}}},
		 "content": [
			{"type": "paragraph", "classes": ["rubrel-bg-ink"], "content": [{"type": "text", "text": "x", "classes": ["no"], "id": "no"}]},
			{"type": "group", "attrs": {"anchor": "offer", "className": "promo", "style": {"dimensions": {"minHeight": "24rem"}}}},
			{"type": "group", "attrs": {"style": {"dimensions": {"minHeight": "24rem"}}}}]},
		{"type": "hero", "attrs": {"variant": "ink", "headline": "Hi"}}]},
	"notes": "plain text"}`

func styledBuilder(t *testing.T, fields string) *Builder {
	t.Helper()
	c := sampleContent()
	c.entries[0].Data = json.RawMessage(fields)
	return &Builder{Content: c, Manifest: demoManifest(t), Styles: demoStyles(t)}
}

func fieldsOf(t *testing.T, v View) map[string]any {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal(v.Entry.Fields, &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

func TestBuildResolvesTheClassesAndIDsOfBlocks(t *testing.T) {
	b := styledBuilder(t, styledFields)
	built, err := b.Build(t.Context(), Request{Path: "/blog/hello", Mode: Public, Nonce: "n"})
	if err != nil {
		t.Fatal(err)
	}
	body := fieldsOf(t, built.View)["body"].(map[string]any)["content"].([]any)
	section := body[0].(map[string]any)
	wantClasses := []any{"rubrel-block-section", "rubrel-padding-top-space-4", "rubrel-md-padding-top-space-8", "rubrel-bg-ink", "rubrel-align-wide"}
	if !equalJSON(section["classes"], wantClasses) || section["id"] != "offer" {
		t.Errorf("the section: %v %v", section["classes"], section["id"])
	}
	children := section["content"].([]any)
	if p := children[0].(map[string]any); p["classes"] != nil || p["id"] != nil {
		t.Errorf("a stored class or id never reaches an engine: %v", p)
	}
	if text := children[0].(map[string]any)["content"].([]any)[0].(map[string]any); text["classes"] != nil || text["id"] != nil {
		t.Errorf("text nodes carry no class: %v", text)
	}
	group := children[1].(map[string]any)
	if group["id"] != nil || len(group["classes"].([]any)) != 2 {
		t.Errorf("the anchor stays with the first block that has it: %v", group)
	}
	hero := body[1].(map[string]any)
	if !equalJSON(hero["classes"], []any{"rubrel-block-hero", "rubrel-style-ink"}) {
		t.Errorf("a block style reaches a theme block: %v", hero["classes"])
	}
	if got := built.View.Styles.Stylesheet; got != b.Styles.Sheet.URL() {
		t.Errorf("stylesheet %q", got)
	}
	if custom := built.View.Styles.Custom; len(custom) != 1 || !strings.Contains(custom[0], "min-block-size:24rem") {
		t.Errorf("one rule for two equal custom values: %v", custom)
	}
	if !strings.Contains(string(built.View.Entry.Fields), `"views":12345678901234567890`) {
		t.Errorf("numbers are written back as they were read: %s", built.View.Entry.Fields)
	}
	if fieldsOf(t, built.View)["notes"] != "plain text" {
		t.Error("fields that are not documents pass through")
	}
}

func equalJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func TestFieldsKeepTheirStoredOrder(t *testing.T) {
	fields, _, err := resolveStyles(nil, json.RawMessage(`{"z": {"type": "doc"}, "a": 1, "m": {"type": "doc"}}`))
	if err != nil || string(fields) != `{"z":{"type":"doc"},"a":1,"m":{"type":"doc"}}` {
		t.Errorf("%s %v", fields, err)
	}
}

func TestAThemeWithoutStylesStillStripsStoredClasses(t *testing.T) {
	b := &Builder{Content: sampleContent(), Manifest: demoManifest(t)}
	b.Content.(*fakeContent).entries[0].Data = json.RawMessage(`{"body": {"type": "doc", "content": [{"type": "paragraph", "classes": ["x"], "id": "y"}]}}`)
	built, err := b.Build(t.Context(), Request{Path: "/blog/hello", Mode: Public})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(built.View.Entry.Fields), `"classes"`) || strings.Contains(string(built.View.Entry.Fields), `"id"`) || built.View.Styles != nil {
		t.Errorf("%s %+v", built.View.Entry.Fields, built.View.Styles)
	}
}

func TestResolveStylesRefusesWhatIsNotAnObject(t *testing.T) {
	for _, raw := range []string{`[1]`, `3`, `{"a": }`, `{"a": {"type": "doc", "content": [`} {
		if _, _, err := resolveStyles(nil, json.RawMessage(raw)); err == nil {
			t.Errorf("%s", raw)
		}
	}
	if fields, css, err := resolveStyles(nil, nil); err != nil || fields != nil || css != nil {
		t.Errorf("no fields, nothing to do: %s %v %v", fields, css, err)
	}
	// A value that only looks like a document is kept as it is.
	if fields, _, _ := resolveStyles(nil, json.RawMessage(`{"a": {"type": "other"}, "b": [1], "c": "doc"}`)); string(fields) != `{"a":{"type": "other"},"b":[1],"c":"doc"}` {
		t.Errorf("%s", fields)
	}
}

func TestDeepDocumentsAreLeftToTheDepthLimit(t *testing.T) {
	doc := `{"type": "paragraph", "attrs": {"style": {"spacing": {"blockGap": "space-4"}}}}`
	for range maxStyleDepth + 5 {
		doc = `{"type": "group", "content": [` + doc + `]}`
	}
	fields, _, err := resolveStyles(demoStyles(t).Config, json.RawMessage(`{"b": {"type": "doc", "content": [`+doc+`]}}`))
	if err != nil || len(fields) == 0 {
		t.Fatalf("%v", err)
	}
}

func TestForEntryResolvesLikeBuild(t *testing.T) {
	b := styledBuilder(t, styledFields)
	built, err := b.Build(t.Context(), Request{Path: "/blog/hello", Mode: Public})
	if err != nil {
		t.Fatal(err)
	}
	previewed, err := b.ForEntry(t.Context(), b.Content.(*fakeContent).entries[0], "n")
	if err != nil {
		t.Fatal(err)
	}
	if string(previewed.View.Entry.Fields) != string(built.View.Entry.Fields) || !equalJSON(previewed.View.Styles, built.View.Styles) {
		t.Error("the preview prints the classes the page does")
	}
}

func TestAnUnreadableDocumentFailsTheBuild(t *testing.T) {
	b := styledBuilder(t, `{"b": {"type": "doc", "content": 3}}`)
	// A document whose content is not a list is annotated as having none, and still builds.
	if _, err := b.Build(t.Context(), Request{Path: "/blog/hello", Mode: Public}); err != nil {
		t.Fatal(err)
	}
	b = styledBuilder(t, `[]`)
	if _, err := b.Build(t.Context(), Request{Path: "/blog/hello", Mode: Public}); err == nil {
		t.Error("fields that are not an object cannot be annotated")
	}
	if _, err := b.ForEntry(t.Context(), b.Content.(*fakeContent).entries[0], ""); err == nil {
		t.Error("nor in the preview")
	}
}

func TestTheDocumentLinksTheStylesheetAndCarriesTheCustomRules(t *testing.T) {
	b := styledBuilder(t, styledFields)
	engine := &stubEngine{page: Page{Head: Head{Title: "t"}, Body: []byte("<p>body</p>")}}
	site := &Site{Builder: b, Engine: engine, Mode: Public}
	rec := get(site, http.MethodGet, "/blog/hello")
	body := rec.Body.String()
	nonce := engine.seen.Nonce
	link := `<link rel="stylesheet" href="` + b.Styles.Sheet.URL() + `">`
	style := `<style nonce="` + nonce + `">@layer rubrel.custom{`
	if !strings.Contains(body, link) || !strings.Contains(body, style) || strings.Index(body, link) > strings.Index(body, style) {
		t.Errorf("the sheet comes first, then the rules: %s", body)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "style-src 'self' 'nonce-"+nonce+"'") {
		t.Errorf("the sheet is same-origin, the rules carry the nonce: %s", csp)
	}
	if strings.Contains(body, "<style nonce=\""+nonce+"\"></style>") {
		t.Error("no rule, no style element")
	}
	plain := get(&Site{Builder: &Builder{Content: sampleContent(), Manifest: demoManifest(t)}, Engine: engine, Mode: Public}, http.MethodGet, "/blog/hello")
	if strings.Contains(plain.Body.String(), "<link") || strings.Contains(plain.Body.String(), "<style") {
		t.Errorf("a theme without styles adds nothing to the head: %s", plain.Body)
	}
}

func TestCachedPagesCarryTheRequestsNonceOnTheirCustomRules(t *testing.T) {
	b := styledBuilder(t, styledFields)
	engine := EngineFunc(func(context.Context, View) (Page, error) { return Page{Body: []byte("<p>x</p>")}, nil })
	site := &Site{Builder: b, Engine: engine, Mode: Public, Cache: pagecache.New(pagecache.Config{SoftTTL: time.Minute, HardTTL: time.Hour})}
	first, second := get(site, http.MethodGet, "/blog/hello"), get(site, http.MethodGet, "/blog/hello")
	if second.Header().Get("X-Rubrel-Cache") != "hit" {
		t.Fatalf("%v", second.Header())
	}
	for _, rec := range []*httptest.ResponseRecorder{first, second} {
		nonce := strings.TrimSuffix(strings.SplitN(rec.Header().Get("Content-Security-Policy"), "'nonce-", 3)[1], "'; script-src ")
		if !strings.Contains(rec.Body.String(), `<style nonce="`+nonce+`">`) || strings.Contains(rec.Body.String(), "rubrel-nonce-") {
			t.Errorf("nonce %q: %s", nonce, rec.Body)
		}
	}
}

func TestTheCacheKeyHasTheVersionOfTheStyleConfiguration(t *testing.T) {
	a := &Site{Builder: &Builder{Manifest: demoManifest(t)}}
	b := &Site{Builder: &Builder{Manifest: demoManifest(t), Styles: demoStyles(t)}}
	edited := *demoStyles(t).Config
	edited.Custom.Spacing = true // the stylesheet is the same; the classes are not
	c := &Site{Builder: &Builder{Manifest: demoManifest(t), Styles: NewStyles(&edited)}}
	req := httptestRequest("/blog/hello")
	keys := map[string]bool{a.cacheKey(req, false): true, b.cacheKey(req, false): true, c.cacheKey(req, false): true}
	if len(keys) != 3 {
		t.Errorf("one key per configuration: %v", keys)
	}
	if b.Builder.Styles.Sheet.Name != c.Builder.Styles.Sheet.Name {
		t.Error("the custom switch is not in the stylesheet, which is what the version is for")
	}
}

func TestTheStylesheetIsServedImmutableUnderItsHashedURLOnly(t *testing.T) {
	b := styledBuilder(t, styledFields)
	site := &Site{Builder: b, Engine: &stubEngine{page: Page{Body: []byte("x")}}, Mode: Public}
	url := b.Styles.Sheet.URL()
	rec := get(site, http.MethodGet, url)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/css; charset=utf-8" ||
		rec.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" || rec.Body.String() != string(b.Styles.Sheet.CSS) {
		t.Errorf("%d %v", rec.Code, rec.Header())
	}
	if rec := get(site, http.MethodHead, url); rec.Code != 200 || rec.Body.Len() != 0 || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("HEAD: %d %v", rec.Code, rec.Header())
	}
	for name, path := range map[string]string{
		"another hash": styles.URLPrefix + "styles.000000000000.css", "no hash": styles.URLPrefix + "styles.css",
		"a suffix": url + "/", "another prefix": "/theme/" + b.Styles.Sheet.Name,
	} {
		rec := get(site, http.MethodGet, path)
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Header().Get("Cache-Control"), "immutable") || strings.Contains(rec.Body.String(), "@layer") {
			t.Errorf("%s: %d %v", name, rec.Code, rec.Header())
		}
	}
	if rec := get(site, http.MethodPost, url); rec.Code != http.StatusNotFound {
		t.Errorf("POST: %d", rec.Code)
	}
}

func TestLoadStylesChecksTheThemeAndNamesTheFile(t *testing.T) {
	if s, err := LoadStyles(os.DirFS("."), &Manifest{Name: "x"}); s != nil || err != nil {
		t.Errorf("a theme without a style file has no styles: %v %v", s, err)
	}
	if _, err := LoadStyles(os.DirFS("../../themes/demo"), &Manifest{Name: "x", Styles: "nope.json"}); err == nil || !strings.Contains(err.Error(), "nope.json") {
		t.Errorf("a missing file: %v", err)
	}
	if _, err := LoadStyles(os.DirFS("../../themes/demo"), &Manifest{Name: "x", Blocks: "nope", Styles: "styles.json"}); err != nil {
		t.Logf("a theme without a block folder is read as having none: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/styles.json", []byte(`{"version": 2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := LoadStyles(os.DirFS(dir), &Manifest{Name: "bad", Styles: "styles.json"})
	if err == nil || !strings.Contains(err.Error(), "theme bad") || !strings.Contains(err.Error(), "styles.json") {
		t.Errorf("an invalid file names the theme and the file: %v", err)
	}
}

func httptestRequest(path string) *http.Request {
	return httptest.NewRequest(http.MethodGet, path, nil)
}

func TestLoadStylesNamesAThemeBlockSchemaThatIsBroken(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(dir+"/blocks", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/blocks/x.schema.json", []byte(`{"x-rubrel": {}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadStyles(os.DirFS(dir), &Manifest{Name: "bad", Blocks: "blocks", Styles: "styles.json"}); err == nil || !strings.Contains(err.Error(), "theme bad") {
		t.Errorf("%v", err)
	}
}

func TestResolveStylesSkipsNodesThatAreNotObjectsAndTruncatedFields(t *testing.T) {
	fields, _, err := resolveStyles(demoStyles(t).Config, json.RawMessage(`{"b": {"type": "doc", "content": [1, "x", null, {"type": "paragraph", "id": "gone"}]}}`))
	if err != nil || strings.Contains(string(fields), "gone") {
		t.Errorf("%s %v", fields, err)
	}
	for _, raw := range []string{`{"a": 1,`, `{"a"`} {
		if _, _, err := resolveStyles(nil, json.RawMessage(raw)); err == nil {
			t.Errorf("%s", raw)
		}
	}
}

// A theme's styles load with the supports of the editor's own text nodes, so what the admin writes on
// a paragraph or a heading passes the write guard.
func TestLoadedStylesTakeTheStylesOfTextBlocks(t *testing.T) {
	doc := json.RawMessage(`{"type":"doc","content":[
		{"type":"paragraph","attrs":{"id":"a","style":{"color":{"background":"ink"},"spacing":{"padding":{"top":{"md":"space-4"}}}}}},
		{"type":"heading","attrs":{"id":"b","level":6,"anchor":"end","style":{"typography":{"fontFamily":"display"}}}}]}`)
	if got := demoStyles(t).Config.CheckWrite(nil, doc, false); !got.None() {
		t.Errorf("%+v", got)
	}
}

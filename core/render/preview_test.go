package render

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/preview"
)

// Spec: ADR-0041 (device preview behind a signed token scoped to one entry revision), ADR-0038.

type entryReader struct {
	c   *fakeContent
	err error
}

func (r entryReader) Entry(_ context.Context, collection, id string) (content.Entry, error) {
	if r.err != nil {
		return content.Entry{}, r.err
	}
	for _, e := range r.c.entries {
		if e.Collection == collection && e.ID == id {
			return e, nil
		}
	}
	return content.Entry{}, content.ErrNotFound
}

type previewFixture struct {
	handler *PreviewHandler
	content *fakeContent
	signer  *preview.Signer
	now     *time.Time
}

func newPreview(t *testing.T) previewFixture {
	t.Helper()
	c := sampleContent()
	for i := range c.entries {
		c.entries[i].UpdatedAt = time.Unix(1_700_000_000, int64(i))
	}
	now := time.Unix(1_800_000_000, 0)
	signer := preview.NewSigner([]byte("secret"), time.Minute)
	engine := EngineFunc(func(_ context.Context, v View) (Page, error) {
		return Page{Head: Head{Title: "preview"}, Body: []byte("<p>" + v.Entry.Status + " " + v.Entry.Slug + " nonce=" + v.Nonce + " mode=" + string(v.Mode) + "</p>")}, nil
	})
	site := &Site{Builder: &Builder{Content: c, Manifest: demoManifest(t)}, Engine: engine, Mode: Preview}
	return previewFixture{&PreviewHandler{Site: site, Entries: entryReader{c: c}, Signer: signer}, c, signer, &now}
}

func (f previewFixture) get(method, token string, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, PreviewPrefix+token, nil)
	for k, v := range header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func (f previewFixture) token(collection, id string) string {
	for _, e := range f.content.entries {
		if e.Collection == collection && e.ID == id {
			tok, _ := f.signer.Sign(collection, id, e.UpdatedAt)
			return tok
		}
	}
	panic("no such entry")
}

// expect checks the status of an entry's preview and a text of its body.
func (f previewFixture) expect(t *testing.T, collection, id string, status int, text string) {
	t.Helper()
	if rec := f.get(http.MethodGet, f.token(collection, id), nil); rec.Code != status || !strings.Contains(rec.Body.String(), text) {
		t.Errorf("%d %s, want %d with %q", rec.Code, rec.Body, status, text)
	}
}

func TestAPreviewShowsTheDraftOfOneEntry(t *testing.T) {
	f := newPreview(t)
	rec := f.get(http.MethodGet, f.token("articles", "a2"), nil) // a2 is a draft
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "draft draft nonce=") || !strings.Contains(body, "mode=preview") || !strings.Contains(body, `<meta name="robots" content="noindex">`) {
		t.Fatalf("%d %s", rec.Code, body)
	}
	h := rec.Header()
	csp := h.Get("Content-Security-Policy")
	nonce := strings.TrimSuffix(strings.SplitN(csp, "'nonce-", 3)[1], "'; script-src ")
	if !strings.Contains(body, "nonce="+nonce) || !strings.Contains(csp, "frame-ancestors 'self'") || strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("the page carries the request's nonce, and only the admin may frame it: %s", csp)
	}
	if h.Get("Cache-Control") != "no-store" || h.Get("Referrer-Policy") != "no-referrer" || h.Get("X-Robots-Tag") != "noindex" || len(h.Values("Set-Cookie")) != 0 {
		t.Errorf("headers %v", h)
	}
}

// Spec: F-EDIT-06: the preview beside the editor stays where it was scrolled to. Only a preview has the script.
func TestAPreviewPageSaysWhereItIsScrolled(t *testing.T) {
	f := newPreview(t)
	f.expect(t, "articles", "a2", http.StatusOK, "rubrel:preview-scroll")
	public := &Site{Builder: f.handler.Site.Builder, Engine: f.handler.Site.Engine, Mode: Public}
	if page := public.document("en", Page{}, pageHead{}, nil, "n"); strings.Contains(string(page), "<script") {
		t.Errorf("a public page carries the preview's script: %s", page)
	}
}

func TestAPreviewIgnoresTheSession(t *testing.T) {
	f := newPreview(t)
	header := http.Header{"Cookie": {"session=admin"}, "Authorization": {"Bearer admin-token"}}
	if rec := f.get(http.MethodGet, "forged", header); rec.Code != http.StatusNotFound {
		t.Errorf("a session does not make a forged token work: %d", rec.Code)
	}
	if rec := f.get(http.MethodGet, f.token("articles", "a2"), header); rec.Code != http.StatusOK || strings.Contains(strings.Join(rec.Header().Values("Vary"), ","), "Cookie") {
		t.Errorf("a valid token works the same with a session: %d %v", rec.Code, rec.Header())
	}
}

func TestPreviewRefusals(t *testing.T) {
	f := newPreview(t)
	tok := f.token("articles", "a2")
	f.content.entries[1].UpdatedAt = f.content.entries[1].UpdatedAt.Add(time.Second) // edited after the token
	gone, _ := f.signer.Sign("articles", "missing", time.Now())
	otherCollection, _ := f.signer.Sign("notes", "a2", f.content.entries[1].UpdatedAt) // wrong collection for that id
	for name, c := range map[string]struct {
		token  string
		method string
		status int
		text   string
	}{
		"stale revision":              {tok, http.MethodGet, http.StatusConflict, "changed after"},
		"forged":                      {"abc.def", http.MethodGet, http.StatusNotFound, ""},
		"empty":                       {"", http.MethodGet, http.StatusNotFound, ""},
		"unknown entry":               {gone, http.MethodGet, http.StatusNotFound, ""},
		"entry of another collection": {otherCollection, http.MethodGet, http.StatusNotFound, ""},
		"not a GET":                   {f.token("articles", "a1"), http.MethodPost, http.StatusNotFound, ""},
	} {
		rec := f.get(c.method, c.token, nil)
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.text) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}

func TestAnExpiredPreviewIsGone(t *testing.T) {
	f := newPreview(t)
	expired := preview.NewSigner([]byte("secret"), time.Nanosecond)
	tok, _ := expired.Sign("articles", "a2", f.content.entries[1].UpdatedAt)
	time.Sleep(1100 * time.Millisecond) // expiry is in whole seconds
	if rec := f.get(http.MethodGet, tok, nil); rec.Code != http.StatusGone || !strings.Contains(rec.Body.String(), "expired") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestPreviewFailuresAreExplainedToThePreviewer(t *testing.T) {
	f := newPreview(t)
	f.handler.Site.Engine = EngineFunc(func(context.Context, View) (Page, error) { return Page{}, ErrUnavailable })
	f.expect(t, "articles", "a2", http.StatusServiceUnavailable, "not responding")
	// An entry whose collection has no page.
	f.content.entries = append(f.content.entries, content.Entry{ID: "p1", Collection: "pages", Slug: "x", Locale: "en", Status: "draft", UpdatedAt: time.Unix(5, 0)})
	f.expect(t, "pages", "p1", http.StatusNotFound, "no URL pattern")
	f.content.err = errors.New("database down")
	f.expect(t, "articles", "a2", http.StatusInternalServerError, "")
}

func TestForEntryErrors(t *testing.T) {
	b := &Builder{Content: sampleContent(), Manifest: demoManifest(t)}
	if _, err := b.ForEntry(t.Context(), content.Entry{Collection: "ghost"}, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown collection: %v", err)
	}
	built, err := b.ForEntry(t.Context(), content.Entry{ID: "a1", Collection: "articles", Slug: "x", Locale: "en"}, "n")
	if err != nil || built.View.Mode != Preview || built.View.Entry.URL != "/blog/x" || built.View.Nonce != "n" {
		t.Errorf("%+v %v", built.View, err)
	}
	noTemplate := &Manifest{Name: "t", Version: "1", Engine: EngineReact, Templates: map[string]Template{"home": {}}}
	if _, err := (&Builder{Content: sampleContent(), Manifest: noTemplate}).ForEntry(t.Context(), content.Entry{Collection: "articles"}, ""); !errors.Is(err, ErrNoTemplate) {
		t.Errorf("no entry template: %v", err)
	}
	b.Content.(*fakeContent).err = errors.New("down")
	if _, err := b.ForEntry(t.Context(), content.Entry{Collection: "articles"}, ""); err == nil {
		t.Error("a failing content read")
	}
}

func TestPreviewLinks(t *testing.T) {
	signer := preview.NewSigner([]byte("secret"), time.Minute)
	entry := content.Entry{ID: "a1", Collection: "articles", Slug: "hello", Locale: "en", UpdatedAt: time.Unix(1_700_000_000, 0)}
	p := &Previewer{Signer: signer, Builder: &Builder{Content: sampleContent(), Manifest: demoManifest(t)}}
	link, err := p.Link(t.Context(), entry)
	if err != nil || link.URL != PreviewPrefix+link.Token || !link.ExpiresAt.After(time.Now()) {
		t.Fatalf("%+v %v", link, err)
	}
	if c, err := signer.Verify(link.Token); err != nil || c.Entry != "a1" || c.Revision != entry.UpdatedAt.UnixNano() {
		t.Errorf("%+v %v", c, err)
	}
	headless := &Manifest{Name: "front", Version: "1", Engine: EngineHeadless, Preview: "https://front.test/api/preview?token={token}&path={path}"}
	p.Builder = &Builder{Content: sampleContent(), Manifest: headless}
	// The headless manifest declares no template, so a path cannot be built: the error says so.
	if _, err := p.Link(t.Context(), entry); err == nil {
		t.Error("a headless theme without an entry template")
	}
	headless.Templates = map[string]Template{"entry": {}}
	link, err = p.Link(t.Context(), entry)
	want := "https://front.test/api/preview?token=" + link.Token + "&path=%2Fblog%2Fhello"
	if err != nil || link.URL != want {
		t.Errorf("%s, want %s (%v)", link.URL, want, err)
	}
}

func TestPreviewURLEscapes(t *testing.T) {
	m := &Manifest{Preview: "https://x.test/p?token={token}&path={path}"}
	if got := m.PreviewURL("a.b-c", "/a b/é?x=1&y"); got != "https://x.test/p?token=a.b-c&path=%2Fa+b%2F%C3%A9%3Fx%3D1%26y" {
		t.Error(got)
	}
}

// ADR 0013: the preview of someone who may not read a field is built without it.
func TestAPreviewLeavesOutTheFieldsHiddenFromItsAuthor(t *testing.T) {
	f := newPreview(t)
	f.handler.Site.Engine = EngineFunc(func(_ context.Context, v View) (Page, error) {
		return Page{Body: v.Entry.Fields}, nil
	})
	entry := f.content.entries[0] // a1 has a title
	token, _ := f.signer.Sign(entry.Collection, entry.ID, entry.UpdatedAt, "title")
	claims, err := f.signer.Verify(token)
	if err != nil || !f.signer.Hides(claims, "title") || f.signer.Hides(claims, "body") || slices.Contains(claims.Hidden, "title") {
		t.Fatalf("Verify() = %+v, %v", claims, err)
	}
	if rec := f.get(http.MethodGet, token, nil); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "Hello") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

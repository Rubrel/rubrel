package adminui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func get(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

// The binary embeds dist/, which holds at least its placeholder.
func TestFiles(t *testing.T) {
	if _, err := Files().Open(".gitkeep"); err != nil {
		t.Fatal(err)
	}
}

// ADR 0046: the binary serves the admin's page under a content security policy, and its hashed assets
// as immutable; nothing else of the build.
func TestHandler(t *testing.T) {
	h := Handler(fstest.MapFS{
		"index.html":      {Data: []byte("<!doctype html><title>admin</title>")},
		"assets/app-1.js": {Data: []byte("run()")},
		"secret.txt":      {Data: []byte("no")},
	})
	page := get(h, http.MethodGet, "/admin/")
	if page.Code != 200 || !strings.Contains(page.Body.String(), "admin") ||
		!strings.Contains(page.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("page = %d %v", page.Code, page.Header())
	}
	script := get(h, http.MethodGet, "/admin/assets/app-1.js")
	if script.Code != 200 || script.Body.String() != "run()" || !strings.Contains(script.Header().Get("Cache-Control"), "immutable") ||
		!strings.Contains(script.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("asset = %d %v", script.Code, script.Header())
	}
	if rec := get(h, http.MethodGet, "/admin"); rec.Code != http.StatusPermanentRedirect || rec.Header().Get("Location") != "/admin/" {
		t.Fatalf("/admin = %d %v", rec.Code, rec.Header())
	}
	for _, path := range []string{"/admin/secret.txt", "/admin/assets/", "/admin/assets/none.js", "/admin/assets/../secret.txt"} {
		if rec := get(h, http.MethodGet, path); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", path, rec.Code)
		}
	}
	if rec := get(h, http.MethodPost, "/admin/"); rec.Code != http.StatusNotFound {
		t.Errorf("POST = %d, want 404", rec.Code)
	}
}

func TestUnbuiltAdminSaysSo(t *testing.T) {
	rec := get(Handler(fstest.MapFS{}), http.MethodGet, "/admin/index.html")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "make build") {
		t.Fatalf("unbuilt = %d %s", rec.Code, rec.Body)
	}
}

// Spec: ADR-0049: the admin shows the library's files from the configured origins, http ones included.
func TestTheMediaOriginsMayShowImages(t *testing.T) {
	files := fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}
	rec := get(Handler(files, "http://localhost:8082"), http.MethodGet, "/admin/")
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "img-src 'self' data: blob: https: http://localhost:8082; media-src 'self' https: http://localhost:8082;") {
		t.Errorf("Content-Security-Policy = %q", csp)
	}
}

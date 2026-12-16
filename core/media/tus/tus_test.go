package tus

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/media"
)

// Round-trip and security tests of the resumable upload endpoint (F-MED-01, ADR 0026). Requests are
// served in process: no network, no server.

const mount = "/admin/uploads/"

// actors authorises "alice" and "bob" by the X-Test-Actor header, and nobody else.
func actors(r *http.Request) (string, error) {
	switch a := r.Header.Get("X-Test-Actor"); a {
	case "alice", "bob":
		return a, nil
	}
	return "", ErrForbidden
}

type fixture struct {
	h       http.Handler
	svc     *media.Service
	staging string
}

func newFixture(t *testing.T, store media.Storage, limits media.Limits) fixture {
	t.Helper()
	if store == nil {
		local, err := media.NewLocalStorage(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = local.Close() })
		store = local
	}
	svc, err := media.NewService(media.NewMemoryRepository(), store, limits)
	if err != nil {
		t.Fatal(err)
	}
	staging := t.TempDir()
	h, err := NewHandler(Config{Path: mount, StagingDir: staging, Authorize: actors}, svc)
	if err != nil {
		t.Fatalf("NewHandler() = %v", err)
	}
	return fixture{h: h, svc: svc, staging: staging}
}

func (f fixture) do(method, target, actor string, header map[string]string, body []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, bytes.NewReader(body))
	r.Header.Set("Tus-Resumable", "1.0.0")
	if actor != "" {
		r.Header.Set("X-Test-Actor", actor)
	}
	for k, v := range header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

// metadata encodes an Upload-Metadata header.
func metadata(fields map[string]string) string {
	var parts []string
	for k, v := range fields {
		parts = append(parts, k+" "+base64.StdEncoding.EncodeToString([]byte(v)))
	}
	return strings.Join(parts, ",")
}

// create starts an upload and returns the path of its resource, taken from the Location header.
func (f fixture) create(t *testing.T, actor string, size int, meta string) string {
	t.Helper()
	w := f.do(http.MethodPost, mount, actor, map[string]string{"Upload-Length": strconv.Itoa(size), "Upload-Metadata": meta}, nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("POST = %d %s", w.Code, w.Body)
	}
	loc, err := url.Parse(w.Header().Get("Location"))
	if err != nil || !strings.HasPrefix(loc.Path, mount) {
		t.Fatalf("Location = %q, want an upload under %s", w.Header().Get("Location"), mount)
	}
	return loc.Path
}

func (f fixture) patch(actor, path string, offset int, chunk []byte) *httptest.ResponseRecorder {
	return f.do(http.MethodPatch, path, actor, map[string]string{
		"Content-Type": "application/offset+octet-stream", "Upload-Offset": strconv.Itoa(offset),
	}, chunk)
}

func pngImage(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// stagingIsClean fails if an upload (data or .info file) is left in the staging directory.
func stagingIsClean(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".lock") {
			t.Errorf("staging directory still holds %s", e.Name())
		}
	}
}

func TestResumableUploadRoundTrip(t *testing.T) {
	f := newFixture(t, nil, media.DefaultLimits())
	content := pngImage(t, 64, 48)
	path := f.create(t, "alice", len(content), metadata(map[string]string{"filename": "../../holiday.png", "filetype": "image/png"}))

	half := len(content) / 2
	if w := f.patch("alice", path, 0, content[:half]); w.Code != http.StatusNoContent {
		t.Fatalf("first PATCH = %d %s", w.Code, w.Body)
	}
	// The client resumes: it asks where the upload stopped, then sends the rest.
	head := f.do(http.MethodHead, path, "alice", nil, nil)
	if head.Code != http.StatusOK || head.Header().Get("Upload-Offset") != strconv.Itoa(half) {
		t.Fatalf("HEAD = %d, offset %q; want %d", head.Code, head.Header().Get("Upload-Offset"), half)
	}
	w := f.patch("alice", path, half, content[half:])
	if w.Code != http.StatusNoContent {
		t.Fatalf("last PATCH = %d %s", w.Code, w.Body)
	}
	a, err := f.svc.Asset(t.Context(), w.Header().Get(AssetHeader))
	if err != nil {
		t.Fatalf("Asset(%q) = %v", w.Header().Get(AssetHeader), err)
	}
	if a.MIMEType != "image/png" || a.Width != 64 || a.Height != 48 || a.Filename != "holiday.png" || a.UploadedBy != "alice" {
		t.Fatalf("asset = %+v", a)
	}
	stagingIsClean(t, f.staging)
}

func TestUploadRefusesUnauthorisedRequests(t *testing.T) {
	f := newFixture(t, nil, media.DefaultLimits())
	if w := f.do(http.MethodPost, mount, "", map[string]string{"Upload-Length": "10"}, nil); w.Code != http.StatusForbidden {
		t.Fatalf("POST without an actor = %d, want 403", w.Code)
	}
	if w := f.do(http.MethodPost, mount, "mallory", map[string]string{"Upload-Length": "10"}, nil); w.Code != http.StatusForbidden {
		t.Fatalf("POST by an unknown actor = %d, want 403", w.Code)
	}
	if _, err := NewHandler(Config{Path: mount, StagingDir: t.TempDir()}, f.svc); err == nil {
		t.Fatal("NewHandler() without Authorize succeeded: it must deny by default")
	}
}

func TestUploadsBelongToTheirCreator(t *testing.T) {
	f := newFixture(t, nil, media.DefaultLimits())
	content := pngImage(t, 4, 4)
	// Bob tries to pass the upload off as Alice's through the metadata.
	path := f.create(t, "bob", len(content), metadata(map[string]string{"filename": "a.png", "owner": "alice"}))
	if w := f.do(http.MethodHead, path, "alice", nil, nil); w.Code != http.StatusNotFound {
		t.Fatalf("HEAD by another actor = %d, want 404", w.Code)
	}
	if w := f.patch("alice", path, 0, content); w.Code != http.StatusNotFound {
		t.Fatalf("PATCH by another actor = %d, want 404", w.Code)
	}
	if w := f.do(http.MethodDelete, path, "alice", nil, nil); w.Code != http.StatusNotFound {
		t.Fatalf("DELETE by another actor = %d, want 404", w.Code)
	}
	if w := f.do(http.MethodDelete, path, "bob", nil, nil); w.Code != http.StatusNoContent {
		t.Fatalf("DELETE by the creator = %d %s, want 204", w.Code, w.Body)
	}
	stagingIsClean(t, f.staging)
}

func TestUploadRefusesFilesOutsideThePolicy(t *testing.T) {
	limits := media.DefaultLimits()
	limits.MaxSize = 4096
	f := newFixture(t, nil, limits)
	cases := map[string]struct {
		header map[string]string
		want   int
	}{
		"over the size limit": {map[string]string{"Upload-Length": "4097"}, http.StatusRequestEntityTooLarge},
		"announced svg": {
			map[string]string{"Upload-Length": "10", "Upload-Metadata": metadata(map[string]string{"filetype": "image/svg+xml"})},
			http.StatusUnsupportedMediaType,
		},
		"deferred length": {map[string]string{"Upload-Defer-Length": "1"}, http.StatusNotImplemented},
		"no length":       {nil, http.StatusBadRequest},
	}
	for name, tc := range cases {
		if w := f.do(http.MethodPost, mount, "alice", tc.header, nil); w.Code != tc.want {
			t.Errorf("%s: POST = %d %s, want %d", name, w.Code, w.Body, tc.want)
		}
	}
	stagingIsClean(t, f.staging)
}

func TestUploadSniffsTheFinishedFile(t *testing.T) {
	f := newFixture(t, nil, media.DefaultLimits())
	cases := map[string]struct {
		content []byte
		want    int
	}{
		"html posing as png": {[]byte("<html><script>alert(document.cookie)</script></html>"), http.StatusUnsupportedMediaType},
		"svg posing as png":  {[]byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`), http.StatusUnsupportedMediaType},
		"corrupt png":        {pngImage(t, 2, 2)[:24], http.StatusUnprocessableEntity},
	}
	for name, tc := range cases {
		path := f.create(t, "alice", len(tc.content), metadata(map[string]string{"filename": "photo.png", "filetype": "image/png"}))
		w := f.patch("alice", path, 0, tc.content)
		if w.Code != tc.want || w.Header().Get(AssetHeader) != "" || strings.Contains(w.Body.String(), f.staging) {
			t.Errorf("%s: PATCH = %d %q, want %d without an asset or a server path", name, w.Code, w.Body, tc.want)
		}
	}
	if all, _ := f.svc.Assets(t.Context(), media.Query{}); len(all.Assets) != 0 {
		t.Fatalf("refused uploads became assets: %+v", all)
	}
	stagingIsClean(t, f.staging)
}

func TestUploadPixelLimitIsTooLarge(t *testing.T) {
	limits := media.DefaultLimits()
	limits.MaxPixels = 10
	f := newFixture(t, nil, limits)
	content := pngImage(t, 4, 4)
	path := f.create(t, "alice", len(content), "")
	if w := f.patch("alice", path, 0, content); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("PATCH = %d %s, want 413", w.Code, w.Body)
	}
}

func TestUploadPathsCannotTraverse(t *testing.T) {
	f := newFixture(t, nil, media.DefaultLimits())
	outside := filepath.Join(filepath.Dir(f.staging), "victim")
	if err := os.WriteFile(outside+".info", []byte(`{"ID":"victim","Size":1,"MetaData":{"owner":"alice"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside + ".info") })
	targets := []string{
		mount + "../victim", mount + "..%2fvictim", mount + "%2e%2e%2fvictim", mount + "..%5cvictim",
		mount + "0123456789abcdef0123456789abcdef/../../victim", mount + "not-an-id", mount + "ABCDEF0123456789ABCDEF0123456789",
	}
	for _, target := range targets {
		for _, method := range []string{http.MethodHead, http.MethodPatch, http.MethodDelete} {
			if w := f.do(method, target, "alice", nil, nil); w.Code < 400 {
				t.Errorf("%s %s = %d, want an error", method, target, w.Code)
			}
		}
	}
	if _, err := os.Stat(outside + ".info"); err != nil {
		t.Fatalf("a file outside the staging directory was touched: %v", err)
	}
}

func TestUploadsCannotBeDownloaded(t *testing.T) {
	f := newFixture(t, nil, media.DefaultLimits())
	path := f.create(t, "alice", 10, "")
	if w := f.do(http.MethodGet, path, "alice", nil, nil); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET = %d, want 405: the application never serves uploaded files", w.Code)
	}
}

// brokenStorage fails every write, to check that storage errors stay internal.
type brokenStorage struct{ media.Storage }

func (brokenStorage) Put(context.Context, string, io.Reader) error {
	return errors.New("bucket /srv/secret/path unavailable")
}

func TestUploadHidesInternalErrors(t *testing.T) {
	f := newFixture(t, brokenStorage{}, media.DefaultLimits())
	content := pngImage(t, 2, 2)
	path := f.create(t, "alice", len(content), "")
	w := f.patch("alice", path, 0, content)
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "/srv/secret") {
		t.Fatalf("PATCH = %d %q, want 500 without internal details", w.Code, w.Body)
	}
	stagingIsClean(t, f.staging)
}

func TestNewHandlerChecksItsConfig(t *testing.T) {
	svc, _ := media.NewService(media.NewMemoryRepository(), nil, media.DefaultLimits())
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cases := map[string]Config{
		"relative path":         {Path: "uploads/", StagingDir: t.TempDir(), Authorize: actors},
		"path without a slash":  {Path: "/uploads", StagingDir: t.TempDir(), Authorize: actors},
		"missing staging dir":   {Path: mount, StagingDir: filepath.Join(t.TempDir(), "missing"), Authorize: actors},
		"staging dir is a file": {Path: mount, StagingDir: file, Authorize: actors},
	}
	for name, cfg := range cases {
		if _, err := NewHandler(cfg, svc); err == nil {
			t.Errorf("%s: NewHandler() succeeded", name)
		}
	}
}

// F-MED-05: an upload of bytes already in the library succeeds and tells where the other copy is.
func TestUploadReportsDuplicates(t *testing.T) {
	f := newFixture(t, nil, media.DefaultLimits())
	content := pngImage(t, 8, 8)
	var ids []string
	var headers []string
	for range 2 {
		path := f.create(t, "alice", len(content), metadata(map[string]string{"filename": "a.png", "filetype": "image/png"}))
		w := f.patch("alice", path, 0, content)
		if w.Code != http.StatusNoContent {
			t.Fatalf("PATCH = %d %s", w.Code, w.Body)
		}
		ids = append(ids, w.Header().Get(AssetHeader))
		headers = append(headers, w.Header().Get(DuplicateHeader))
	}
	if headers[0] != "" || headers[1] != ids[0] {
		t.Fatalf("%s = %q then %q, want none then %s", DuplicateHeader, headers[0], headers[1], ids[0])
	}
}

// F-MED-02: an upload names its library; one that does not exist is refused before any byte is sent.
func TestUploadGoesToTheNamedLibrary(t *testing.T) {
	f := newFixture(t, nil, media.DefaultLimits())
	if _, err := f.svc.CreateLibrary(t.Context(), media.Library{Handle: "press", Name: "Press"}); err != nil {
		t.Fatal(err)
	}
	content := pngImage(t, 8, 8)
	meta := func(library string) string {
		return metadata(map[string]string{"filename": "a.png", "filetype": "image/png", LibraryKey: library})
	}
	w := f.patch("alice", f.create(t, "alice", len(content), meta("press")), 0, content)
	a, err := f.svc.Asset(t.Context(), w.Header().Get(AssetHeader))
	if err != nil || a.Library != "press" {
		t.Fatalf("asset = %+v, %v; want it in the press library", a, err)
	}
	refused := f.do(http.MethodPost, mount, "alice", map[string]string{"Upload-Length": "10", "Upload-Metadata": meta("nowhere")}, nil)
	if refused.Code != http.StatusUnprocessableEntity || !strings.Contains(refused.Body.String(), "no such library") {
		t.Errorf("POST to no library = %d %s", refused.Code, refused.Body)
	}
	stagingIsClean(t, f.staging)
}

package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-MED-03, F-MED-05, F-MED-06, ADR-0049: the media library over the API.

type mediaFixture struct {
	t    *testing.T
	h    http.Handler
	svc  *media.Service
	repo *media.MemoryRepository
}

func newMediaFixture(t *testing.T, authz capability.Authorizer) mediaFixture {
	t.Helper()
	store, err := media.NewLocalStorage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	repo := media.NewMemoryRepository()
	svc, err := media.NewService(repo, store, media.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	none := http.NotFoundHandler()
	h := server.Handler(server.Config{Authorizer: authz, Media: &server.Library{
		Service: svc, Delivery: media.NewDelivery("", nil), Uploads: none, Files: none,
	}})
	return mediaFixture{t: t, h: h, svc: svc, repo: repo}
}

func (f mediaFixture) ingest(name string, content []byte) media.Asset {
	f.t.Helper()
	a, err := f.svc.Ingest(f.t.Context(), media.Upload{Filename: name, Size: int64(len(content)), Open: func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(content)), nil
	}})
	if err != nil {
		f.t.Fatal(err)
	}
	return a
}

func (f mediaFixture) send(method, path, body string, want int) map[string]any {
	f.t.Helper()
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, req)
	if w.Code != want {
		f.t.Fatalf("%s %s = %d %s, want %d", method, path, w.Code, w.Body, want)
	}
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func picture(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 400, 200))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestTheLibraryListsDescribesAndCrops(t *testing.T) {
	f := newMediaFixture(t, api.AllowAll{})
	photo := f.ingest("sea.png", picture(t))
	f.ingest("report.pdf", []byte("%PDF-1.7\n"))

	list := f.send(http.MethodGet, "/assets?page%5Bsize%5D=1", "", http.StatusOK)
	first := list["assets"].([]any)[0].(map[string]any)
	if first["filename"] != "report.pdf" || !strings.HasPrefix(first["url"].(string), "/media/") || first["focal_point"] != nil {
		t.Fatalf("first = %v", first)
	}
	next := list["page"].(map[string]any)["next"].(string)
	list = f.send(http.MethodGet, "/assets?kind=image&q=sea&page%5Bafter%5D="+next, "", http.StatusOK)
	got := list["assets"].([]any)[0].(map[string]any)
	if got["id"] != photo.ID || got["thumbnail_url"] == nil || got["preview_url"] == nil || got["width"] != 400.0 {
		t.Fatalf("photo = %v", got)
	}

	path := "/assets/" + photo.ID
	soon := time.Now().AddDate(0, 0, 3).Format(time.DateOnly)
	got = f.send(http.MethodPatch, path, `{"alt": "The sea", "credit": "Ada", "expires_on": "`+soon+`"}`, http.StatusOK)
	if got["alt"] != "The sea" || got["rights"] != "expiring" || got["expires_on"] != soon {
		t.Fatalf("patched = %v", got)
	}
	if n := len(f.send(http.MethodGet, "/assets?expiring=true", "", http.StatusOK)["assets"].([]any)); n != 1 {
		t.Fatalf("expiring = %d files", n)
	}
	got = f.send(http.MethodPatch, path, `{"expires_on": "2001-01-01"}`, http.StatusOK)
	if got["rights"] != "expired" {
		t.Fatalf("rights = %v", got["rights"])
	}
	got = f.send(http.MethodPut, path+"/focal-point", `{"x": 0.2, "y": 0.4}`, http.StatusOK)
	if got["focal_point"].(map[string]any)["x"] != 0.2 {
		t.Fatalf("focal point = %v", got["focal_point"])
	}
	got = f.send(http.MethodPut, path+"/crops/square", `{"x": 10, "y": 0, "width": 200, "height": 200}`, http.StatusOK)
	if got["crops"].(map[string]any)["square"].(map[string]any)["x"] != 10.0 {
		t.Fatalf("crops = %v", got["crops"])
	}
	f.send(http.MethodPut, path+"/crops/square", `{"x": 300, "y": 0, "width": 200, "height": 200}`, http.StatusUnprocessableEntity)
	f.send(http.MethodPut, path+"/crops/banner", `{"x": 0, "y": 0, "width": 1, "height": 1}`, http.StatusBadRequest)
	got = f.send(http.MethodDelete, path+"/crops/square", "", http.StatusOK)
	if got["crops"] != nil {
		t.Fatalf("crops = %v", got["crops"])
	}
	f.send(http.MethodDelete, path+"/crops/square", "", http.StatusNotFound)
	if f.send(http.MethodGet, path, "", http.StatusOK)["alt"] != "The sea" {
		t.Fatal("the file lost its description")
	}
	f.send(http.MethodGet, "/assets?page%5Bafter%5D=nonsense", "", http.StatusUnprocessableEntity)
}

func TestDeletionReportsUsage(t *testing.T) {
	f := newMediaFixture(t, api.AllowAll{})
	photo := f.ingest("sea.png", picture(t))
	f.repo.Used = map[string][]media.Usage{photo.ID: {{Collection: "articles", EntryID: "e1", Slug: "news", Title: "News", Published: true}}}
	path := "/assets/" + photo.ID
	usages := f.send(http.MethodGet, path+"/usages", "", http.StatusOK)
	first := usages["usages"].([]any)[0].(map[string]any)
	if first["entry_id"] != "e1" || first["published"] != true || usages["hidden"] != 0.0 {
		t.Fatalf("usages = %v", usages)
	}
	f.send(http.MethodDelete, path, "", http.StatusConflict)
	f.send(http.MethodDelete, path+"?force=true", "", http.StatusNoContent)
	f.send(http.MethodGet, path, "", http.StatusNotFound)
	f.send(http.MethodGet, path+"/usages", "", http.StatusNotFound)
	f.send(http.MethodDelete, path, "", http.StatusNotFound)
}

// readerOnly may read the library and nothing else.
type readerOnly struct{}

func (readerOnly) Authorize(_ context.Context, p capability.Permission) error {
	if p.Action == capability.Read {
		return nil
	}
	return errors.New("no")
}

func TestTheLibraryNeedsPermissions(t *testing.T) {
	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/assets", ""},
		{http.MethodGet, "/assets/a", ""},
		{http.MethodGet, "/assets/a/usages", ""},
		{http.MethodPatch, "/assets/a", `{}`},
		{http.MethodPut, "/assets/a/focal-point", `{"x": 0, "y": 0}`},
		{http.MethodPut, "/assets/a/crops/wide", `{"x": 0, "y": 0, "width": 1, "height": 1}`},
		{http.MethodDelete, "/assets/a/crops/wide", ""},
		{http.MethodDelete, "/assets/a", ""},
	}
	anonymous, reader := newMediaFixture(t, nil), newMediaFixture(t, readerOnly{})
	none := server.Handler(server.Config{Authorizer: api.AllowAll{}})
	for _, r := range routes {
		anonymous.send(r.method, r.path, r.body, http.StatusUnauthorized)
		if r.method != http.MethodGet {
			reader.send(r.method, r.path, r.body, http.StatusForbidden)
		}
		mediaFixture{t: t, h: none}.send(r.method, r.path, r.body, http.StatusNotFound)
	}
}

// failingList fails to list, as a database that is down would.
type failingList struct{ *media.MemoryRepository }

func (failingList) Assets(context.Context, media.Query) (media.Page, error) {
	return media.Page{}, errors.New("password=secret")
}

func TestLibraryFailuresSayNothing(t *testing.T) {
	svc, err := media.NewService(failingList{media.NewMemoryRepository()}, nil, media.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	h := server.Handler(server.Config{Authorizer: api.AllowAll{}, Media: &server.Library{
		Service: svc, Delivery: media.NewDelivery("", nil), Uploads: http.NotFoundHandler(), Files: http.NotFoundHandler(),
	}})
	body := mediaFixture{t: t, h: h}.send(http.MethodGet, "/assets", "", http.StatusInternalServerError)
	if encoded, _ := json.Marshal(body); strings.Contains(string(encoded), "secret") {
		t.Fatalf("problem = %s", encoded)
	}
}

// F-MED-05: a file the same bytes as another says so, and the list can be narrowed to such files.
func TestTheLibraryShowsDuplicates(t *testing.T) {
	f := newMediaFixture(t, api.AllowAll{})
	img := picture(t)
	first := f.ingest("sea.png", img)
	f.ingest("other.pdf", []byte("%PDF-1.7\n"))
	copied := f.ingest("sea again.png", img)
	only := f.send(http.MethodGet, "/assets?duplicates=true", "", http.StatusOK)["assets"].([]any)
	if len(only) != 2 || only[0].(map[string]any)["id"] != copied.ID {
		t.Fatalf("duplicates only = %v, want the two copies", only)
	}
	if got := only[0].(map[string]any)["duplicates"].([]any); len(got) != 1 || got[0] != first.ID {
		t.Fatalf("duplicates of the copy = %v, want %s", got, first.ID)
	}
	if n := len(f.send(http.MethodGet, "/assets", "", http.StatusOK)["assets"].([]any)); n != 3 {
		t.Fatalf("the list = %d files, want all three", n)
	}
	if f.send(http.MethodGet, "/assets/"+first.ID, "", http.StatusOK)["duplicates"] == nil {
		t.Fatal("the original does not know its copy")
	}
}

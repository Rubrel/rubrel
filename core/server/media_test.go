package server_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/media/imgproxy"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-MED-01, ADR-0049: uploads are authorised, files are served without authentication.

func text(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
}

func TestTheLibraryIsMounted(t *testing.T) {
	svc, err := media.NewService(media.NewMemoryRepository(), nil, media.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	refuse := func(http.Handler) http.Handler { return text("authenticated") }
	h := server.Handler(server.Config{Authenticate: refuse, Site: text("site"), Media: &server.Library{
		Service: svc, Delivery: media.NewDelivery("", nil), Uploads: text("uploads"), Files: text("files"),
	}})
	for path, want := range map[string]string{
		"/media/a/320/x": "files", "/media-kit": "site", server.UploadPath: "authenticated",
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Body.String() != want {
			t.Errorf("GET %s answered by %q, want %q", path, w.Body, want)
		}
	}
}

type refusing struct{}

func (refusing) Authorize(context.Context, capability.Permission) error { return errors.New("no") }

func TestUploadsBelongToTheirActor(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, server.UploadPath, nil)
	if _, err := server.UploadAuthorizer(refusing{})(req); err == nil {
		t.Error("a refused caller may upload")
	}
	// The API open for local development has no principal: uploads belong to a fixed actor.
	if actor, err := server.UploadAuthorizer(api.AllowAll{})(req); err != nil || actor != "local" {
		t.Errorf("open API: actor %q, %v", actor, err)
	}
	principal := auth.UserPrincipal("u1", permission.Compile())
	signedIn := req.WithContext(auth.WithPrincipal(req.Context(), principal))
	if actor, err := server.UploadAuthorizer(api.AllowAll{})(signedIn); err != nil || actor != "u1" {
		t.Errorf("signed in: actor %q, %v", actor, err)
	}
}

// Spec: F-MED-03, ADR-0049: what pages show of a file.
func TestPageSourceGivesPicturesAndDownloads(t *testing.T) {
	repo := media.NewMemoryRepository()
	svc, err := media.NewService(repo, nil, media.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, a := range []media.Asset{
		{ID: "i", Filename: "a.jpg", MIMEType: "image/jpeg", Width: 2000, Height: 1000, Alt: "A"},
		{ID: "f", Filename: "r.pdf", MIMEType: "application/pdf", Size: 1_234_567},
	} {
		created, err := repo.Create(t.Context(), a, audit.Event{})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, created.ID)
	}
	signer, err := imgproxy.New(imgproxy.Config{BaseURL: "http://i.test", Key: "aa", Salt: "bb", Source: "local:///"})
	if err != nil {
		t.Fatal(err)
	}
	source := (&server.Library{Service: svc, Delivery: media.NewDelivery("", signer)}).PageSource()
	picture, found, err := source.Media(t.Context(), ids[0], "square")
	if err != nil || !found || !picture.Image || picture.Alt != "A" || picture.Sizes == "" || len(picture.Sources) != 2 ||
		picture.Width != 1000 || picture.Height != 1000 {
		t.Errorf("image = %+v, %v, %v", picture, found, err)
	}
	file, found, err := source.Media(t.Context(), ids[1], "")
	if err != nil || !found || file.Image || file.Detail != "PDF, 1.2 MB" || file.Filename != "r.pdf" {
		t.Errorf("file = %+v, %v, %v", file, found, err)
	}
	if _, found, err := source.Media(t.Context(), "gone", ""); found || err != nil {
		t.Errorf("a missing file: %v, %v", found, err)
	}
}

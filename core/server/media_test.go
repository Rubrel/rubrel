package server_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/media"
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

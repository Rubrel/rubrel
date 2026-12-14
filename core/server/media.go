package server

import (
	"context"
	"net/http"
	"strings"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/media"
)

// UploadPath is where the resumable upload endpoint is mounted, under the API so that the admin's
// session and its CSRF check apply to it (ADR 0046, ADR 0049).
const UploadPath = "/api/v1/uploads/"

// Library is the media library the server serves (ADR 0049).
type Library struct {
	Service  *media.Service
	Delivery *media.Delivery
	// Uploads is the tus endpoint at UploadPath.
	Uploads http.Handler
	// Files serves renditions and files under media.PublicPrefix, before authentication: the address
	// of a file is what gives access to it.
	Files http.Handler
}

// localActor names who uploads when the API is open without authentication, in local development.
const localActor = "local"

// UploadAuthorizer lets through a request that holds "assets.create" and answers the actor the upload
// belongs to.
func UploadAuthorizer(authz capability.Authorizer) func(*http.Request) (string, error) {
	return func(r *http.Request) (string, error) {
		if err := authz.Authorize(r.Context(), capability.Permission{Resource: "assets", Action: capability.Create}); err != nil {
			return "", err
		}
		return uploader(r.Context()), nil
	}
}

func uploader(ctx context.Context) string {
	if p, ok := auth.PrincipalFrom(ctx); ok {
		return p.UserID()
	}
	return localActor
}

// withFiles sends /media/… to the media files, ahead of the site and of authentication.
func withFiles(next, files http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, media.PublicPrefix) {
			files.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

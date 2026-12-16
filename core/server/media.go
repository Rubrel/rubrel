package server

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/render"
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

// PageSource gives the view builder what image and file blocks show.
func (l *Library) PageSource() render.MediaSource { return pageSource{l} }

type pageSource struct{ library *Library }

// pictureSizes tells browsers how wide an image of a page is shown: the reading column, or the screen.
const pictureSizes = "(min-width: 42rem) 42rem, 100vw"

func (p pageSource) Media(ctx context.Context, id, ratio string) (render.Media, bool, error) {
	a, err := p.library.Service.Lookup(ctx, id)
	if errors.Is(err, media.ErrNotFound) {
		return render.Media{}, false, nil
	}
	if err != nil {
		return render.Media{}, false, err
	}
	if !a.IsImage() {
		return render.Media{Src: p.library.Delivery.Download(a), Filename: a.Filename, Detail: detailOf(a)}, true, nil
	}
	picture := p.library.Delivery.Picture(a, ratio)
	out := render.Media{
		Image: true, Src: picture.Src, Srcset: picture.Srcset, Width: picture.Width, Height: picture.Height, Alt: a.Alt,
	}
	if out.Srcset != "" || len(picture.Sources) > 0 {
		out.Sizes = pictureSizes
	}
	for _, source := range picture.Sources {
		out.Sources = append(out.Sources, render.MediaFormat(source))
	}
	return out, true, nil
}

// detailOf says what a download is, such as "PDF, 1.2 MB".
func detailOf(a media.Asset) string {
	_, kind, _ := strings.Cut(a.MIMEType, "/")
	size, unit := float64(a.Size), "B"
	for _, next := range []string{"KB", "MB", "GB"} {
		if size < 1000 {
			break
		}
		size, unit = size/1000, next
	}
	return fmt.Sprintf("%s, %s %s", strings.ToUpper(kind), strconv.FormatFloat(math.Round(size*10)/10, 'f', -1, 64), unit)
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

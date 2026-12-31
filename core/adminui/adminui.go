// Package adminui serves the admin app (ADR 0046) from files embedded in the binary. `make build`
// copies the built app into dist/ before compiling; a binary built without it says so at /admin/.
package adminui

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed all:dist
var dist embed.FS

// Prefix is the path of the admin. Its screens are hash routes, so it has a single page.
const Prefix = "/admin/"

// policy allows the admin its own scripts only. Styles may be inline: the editor places its toolbars
// and renders theme styles that way. Previews are framed from this site or a headless front end.
func policy(imageOrigins []string) string {
	origins := strings.Join(append([]string{" https:"}, imageOrigins...), " ")
	return "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:" + origins + "; media-src 'self'" + origins + "; " +
		"font-src 'self' data:; frame-src 'self' https: http:; object-src 'none'; base-uri 'none'; " +
		"form-action 'self'; frame-ancestors 'none'"
}

const notBuilt = "The admin is not in this binary. Build it with `make build`.\n"

// Files returns the embedded build of the admin.
func Files() fs.FS {
	files, _ := fs.Sub(dist, "dist") // "dist" is a valid path, so this cannot fail
	return files
}

// Handler serves the admin from files: index.html at /admin/, and its hashed assets. imageOrigins are
// where the media library's files come from besides this site and HTTPS, such as a local imgproxy.
func Handler(files fs.FS, imageOrigins ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == strings.TrimSuffix(Prefix, "/") {
			http.Redirect(w, r, Prefix, http.StatusPermanentRedirect)
			return
		}
		switch name := strings.TrimPrefix(r.URL.Path, Prefix); {
		case name == "" || name == "index.html":
			serveIndex(w, files, policy(imageOrigins))
		case strings.HasPrefix(name, "assets/"):
			serveAsset(w, r, files, path.Clean(name))
		default:
			http.NotFound(w, r)
		}
	})
}

func serveIndex(w http.ResponseWriter, files fs.FS, csp string) {
	page, err := fs.ReadFile(files, "index.html")
	if err != nil {
		http.Error(w, notBuilt, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", csp)
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(page)
}

// serveAsset answers from memory: an embedded file system has no directory to escape, and only regular
// files under assets/ can be read.
func serveAsset(w http.ResponseWriter, r *http.Request, files fs.FS, name string) {
	content, err := fs.ReadFile(files, name)
	if err != nil || !strings.HasPrefix(name, "assets/") {
		http.NotFound(w, r)
		return
	}
	// Asset names carry a hash of their content.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(content))
}

package render

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"

	"github.com/rubrel/rubrel/core/styles"
)

// The files a theme declares for its pages (ADR 0047): stylesheets and the fonts they name. They are
// read once, at startup, and served from memory: a request only ever looks up an exact path among the
// declared ones, so no request can reach another file.

// maxAssetSize bounds one declared file: they are all held in memory.
const maxAssetSize = 2 << 20

// The layer a theme stylesheet is served in: the lowest of ADR 0042's, so that block styles, presets
// and custom values win over the theme's own CSS. The editor puts the same files in the lowest layer
// of its canvas (ADR 0041).
const (
	layerOpen  = "@layer rubrel.theme {\n"
	layerClose = "\n}\n"
)

// These at-rules are invalid inside a layer block: the browser would drop them without a word.
var unwrappable = regexp.MustCompile(`(?i)@(import|charset|namespace)\b`)

var cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

var assetTypes = map[string]string{".css": "text/css; charset=utf-8", ".woff2": "font/woff2"}

type asset struct {
	contentType string
	body        []byte
}

// Assets are a theme's declared files, under one URL prefix that carries the hash of them all: a
// stylesheet reaches a font by its relative path, and a change to any file changes every URL.
type Assets struct {
	files  map[string]asset // by URL path
	sheets []string         // the stylesheets' URL paths, in the manifest's order
}

// LoadAssets reads the files the manifest declares, from the theme folder. A theme that declares a
// file it cannot serve must not start. It returns nil for a theme that declares none.
func LoadAssets(fsys fs.FS, m *Manifest) (*Assets, error) {
	declared := slices.Concat(m.Stylesheets, m.Fonts)
	if len(declared) == 0 {
		return nil, nil
	}
	served := make([]asset, len(declared))
	sum := sha256.New()
	for i, name := range declared {
		body, err := readAsset(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("theme %s: %s: %w", m.Name, name, err)
		}
		served[i] = asset{contentType: assetTypes[path.Ext(name)], body: body}
		sum.Write([]byte(name + "\x00" + strconv.Itoa(len(body)) + "\x00"))
		sum.Write(body)
	}
	prefix := styles.URLPrefix + "assets." + hex.EncodeToString(sum.Sum(nil)[:6]) + "/"
	out := &Assets{files: map[string]asset{}}
	for i, name := range declared {
		url := prefix + path.Clean(name)
		out.files[url] = served[i]
		if i < len(m.Stylesheets) {
			out.sheets = append(out.sheets, url)
		}
	}
	return out, nil
}

// readAsset returns a file as it is served: a font as it is, a stylesheet inside its layer.
func readAsset(fsys fs.FS, name string) ([]byte, error) {
	info, err := fs.Stat(fsys, path.Clean(name))
	switch {
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("is not a regular file")
	case info.Size() > maxAssetSize:
		return nil, fmt.Errorf("is larger than %d bytes", maxAssetSize)
	}
	body, err := fs.ReadFile(fsys, path.Clean(name))
	if err != nil || path.Ext(name) != ".css" {
		return body, err
	}
	if at := unwrappable.Find(cssComment.ReplaceAll(body, nil)); at != nil {
		return nil, fmt.Errorf("%s is not allowed in a theme stylesheet", at)
	}
	return slices.Concat([]byte(layerOpen), body, []byte(layerClose)), nil
}

// Stylesheets are the URL paths a page links, in order. A nil Assets has none.
func (a *Assets) Stylesheets() []string {
	if a == nil {
		return nil
	}
	return a.sheets
}

// serves reports whether the request is for a declared file: its exact URL, and a method that reads.
func (a *Assets) serves(r *http.Request) bool {
	if a == nil || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		return false
	}
	_, ok := a.files[r.URL.Path]
	return ok
}

// serve writes a declared file. The URL carries the hash of the theme's files, so the answer never
// changes: any cache may keep it for good.
func (a *Assets) serve(w http.ResponseWriter, r *http.Request) {
	file := a.files[r.URL.Path]
	h := w.Header()
	h.Set("Content-Type", file.contentType)
	h.Set("Content-Length", strconv.Itoa(len(file.body)))
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	h.Set("X-Content-Type-Options", "nosniff")
	// Browsers fetch fonts with CORS, and the preview iframe is sandboxed without allow-same-origin: its
	// origin is opaque, so without this header its fonts fail (ADR 0041). The files are public.
	h.Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(file.body)
	}
}

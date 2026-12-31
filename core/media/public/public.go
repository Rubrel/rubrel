// Package public serves the media library's files to anyone who holds their address (ADR 0049): image
// renditions rendered here, for installs without imgproxy, and the files that are not images. The
// uploaded bytes of an image are never sent: a rendition is decoded and encoded again, which drops
// EXIF data such as GPS positions and anything hidden in the file.
//
// Every response carries a sandboxing Content-Security-Policy and nosniff, so a file opened on its own
// can neither run a script nor be read as another type.
package public

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/rubrel/rubrel/core/media"
)

// Assets reads assets and their originals without permission checks: the address is the access.
type Assets interface {
	Lookup(ctx context.Context, id string) (media.Asset, error)
	Original(ctx context.Context, a media.Asset) (io.ReadCloser, error)
}

// decoders bounds how many images are decoded at once: one of 50 megapixels takes about 200 MB.
const decoders = 2

type handler struct {
	assets Assets
	cache  media.Cache
	slots  chan struct{}
}

// NewHandler serves media.PublicPrefix from assets, keeping renditions it made in cache.
func NewHandler(assets Assets, cache media.Cache) http.Handler {
	return &handler{assets: assets, cache: cache, slots: make(chan struct{}, decoders)}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	// <id>/<rendition>/<name>: the name is for people and is not read.
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, media.PublicPrefix), "/")
	if len(parts) != 3 {
		http.NotFound(w, r)
		return
	}
	a, err := h.assets.Lookup(r.Context(), parts[0])
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if parts[1] == media.FileRendition {
		h.file(w, r, a)
		return
	}
	h.image(w, r, a, parts[1])
}

func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, media.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	slog.ErrorContext(r.Context(), "serve media", "path", r.URL.Path, "error", err)
	http.Error(w, "the file cannot be served", http.StatusInternalServerError)
}

func secure(w http.ResponseWriter, contentType string) {
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	// Public media may be shown by a headless front end, on another origin.
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")
	h.Set("Cache-Control", "public, max-age=86400")
}

// file sends the original bytes of a file that is not an image, with the type sniffed at upload. Only
// video and audio play in the page; anything else is downloaded.
func (h *handler) file(w http.ResponseWriter, r *http.Request, a media.Asset) {
	if a.IsImage() {
		http.NotFound(w, r)
		return
	}
	original, err := h.assets.Original(r.Context(), a)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer func() { _ = original.Close() }()
	disposition := "attachment"
	if a.Is(media.KindVideo) || a.Is(media.KindAudio) {
		disposition = "inline"
	}
	secure(w, a.MIMEType)
	// A browser reads a video's captions from another origin, such as RUBREL_MEDIA_URL, only when both the
	// captions and the video allow it. Nothing here depends on who asks: the request carries no cookie.
	if disposition == "inline" || a.Is(media.KindCaptions) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": a.Filename}))
	if seeker, ok := original.(io.ReadSeeker); ok {
		http.ServeContent(w, r, "", a.CreatedAt, seeker) // range requests, for video
		return
	}
	w.Header().Set("Content-Length", strconv.FormatInt(a.Size, 10))
	if r.Method == http.MethodGet {
		_, _ = io.Copy(w, original)
	}
}

// parseRendition reads "<width>" or "<width>-<ratio>" and checks it is one the site asks for.
func parseRendition(a media.Asset, name string) (width int, ratio string, ok bool) {
	number, ratio, cut := strings.Cut(name, "-")
	width, err := strconv.Atoi(number)
	ok = err == nil && a.IsImage() && number == strconv.Itoa(width) &&
		(!cut || slices.Contains(media.Ratios(), ratio)) && slices.Contains(media.Widths(a, ratio), width)
	return width, ratio, ok
}

// cacheKey names a rendition by everything that shapes it, under the asset's own directory.
func cacheKey(a media.Asset, width int, ratio string) string {
	shape := sha256.Sum256(fmt.Appendf(nil, "%d %v", width, media.Region(a, ratio)))
	return CacheDir(a.ID) + "/" + hex.EncodeToString(shape[:16]) + ".img"
}

// CacheDir is where the renditions of an asset are kept, for removal with the asset.
func CacheDir(id string) string {
	return "renditions/" + strings.ReplaceAll(id, "-", "")
}

func (h *handler) image(w http.ResponseWriter, r *http.Request, a media.Asset, name string) {
	width, ratio, ok := parseRendition(a, name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	key := cacheKey(a, width, ratio)
	data, err := h.cached(r.Context(), key)
	if err != nil {
		data, err = h.render(r.Context(), a, width, ratio, key)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	secure(w, http.DetectContentType(data)) // JPEG or PNG, as encoded here
	http.ServeContent(w, r, "", a.UpdatedAt, bytes.NewReader(data))
}

func (h *handler) cached(ctx context.Context, key string) ([]byte, error) {
	f, err := h.cache.Open(ctx, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(f)
}

func (h *handler) render(ctx context.Context, a media.Asset, width int, ratio, key string) ([]byte, error) {
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	original, err := h.assets.Original(ctx, a)
	if err != nil {
		return nil, err
	}
	defer func() { _ = original.Close() }()
	data, err := rendition(original, a, width, ratio)
	if err != nil {
		return nil, err
	}
	// A rendition that cannot be kept (a full disk, another request writing it) is still served.
	if err := h.cache.Put(ctx, key, bytes.NewReader(data)); err != nil {
		slog.DebugContext(ctx, "keep rendition", "key", key, "error", err)
	}
	return data, nil
}

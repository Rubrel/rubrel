package render

import (
	"context"
	"crypto/rand"
	_ "embed" // the preview page's script
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/preview"
)

// PreviewPrefix is where preview pages are served: /preview/<token>.
const PreviewPrefix = "/preview/"

// previewScript keeps the place in the page from one preview to the next (the editor's side-by-side preview).
//
//go:embed preview.js
var previewScript string

// EntryReader is what the preview reads: one entry, whatever its status.
type EntryReader interface {
	Entry(ctx context.Context, collection, id string) (content.Entry, error)
}

// PreviewHandler serves the draft of one entry to the device preview (ADR 0041, rendering plan section 3).
//
// The page is reached with a signed token scoped to one entry revision. The handler never looks at
// cookies or the Authorization header: the preview iframe is sandboxed without allow-same-origin, so it
// holds no session, and a session that the browser still sends must not widen what a token allows.
type PreviewHandler struct {
	// Site renders the page; it must be in Preview mode and have no cache.
	Site    *Site
	Entries EntryReader
	Signer  *preview.Signer
}

// ServeHTTP implements http.Handler.
func (p *PreviewHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	// The page may be framed by the admin, which is the same origin as this server: no one else.
	nonce := rand.Text()
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self' 'nonce-"+nonce+"'; script-src 'nonce-"+nonce+
		"'; img-src "+p.Site.Builder.imageSources()+"; font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		p.Site.writeError(w, r, http.StatusNotFound, errNotGet)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, PreviewPrefix)
	claims, err := p.Signer.Verify(token)
	switch {
	case errors.Is(err, preview.ErrExpired):
		p.Site.writeError(w, r, http.StatusGone, errPreviewExpired)
		return
	case err != nil:
		p.Site.writeError(w, r, http.StatusNotFound, ErrNotFound)
		return
	}
	entry, err := p.Entries.Entry(r.Context(), claims.Collection, claims.Entry)
	if err != nil {
		p.Site.writeError(w, r, http.StatusNotFound, ErrNotFound)
		return
	}
	if entry.UpdatedAt.UnixNano() != claims.Revision {
		p.Site.writeError(w, r, http.StatusConflict, errPreviewStale)
		return
	}
	entry.Data = content.WithoutFields(entry.Data, p.hidden(claims, entry.Data))
	built, err := p.Site.Builder.ForEntry(r.Context(), entry, nonce)
	if err != nil {
		p.Site.fail(w, r, err)
		return
	}
	item, err := p.Site.respond(r.Context(), built, http.StatusOK, false)
	if err != nil {
		p.Site.fail(w, r, err)
		return
	}
	p.Site.write(w, item, nonce, "")
}

var (
	errPreviewExpired = errors.New("this preview link has expired: refresh the preview")
	errPreviewStale   = errors.New("the entry changed after this preview link was made: refresh the preview")
)

// Link is what the editor opens in the preview iframe.
type Link struct {
	Token     string
	URL       string
	ExpiresAt time.Time
}

// Previewer makes preview links for the entries of the site's theme.
type Previewer struct {
	Signer  *preview.Signer
	Builder *Builder
}

// Link signs a token for the entry as it is now. For an engine theme the URL is this server's
// /preview/<token>; for a headless theme it is the theme's preview URL template, filled in with the
// token and the entry's path.
func (p *Previewer) Link(ctx context.Context, e content.Entry) (Link, error) {
	token, expires := p.Signer.Sign(e.Collection, e.ID, e.UpdatedAt, content.HiddenFields(ctx, e.Collection)...)
	link := Link{Token: token, URL: PreviewPrefix + token, ExpiresAt: expires}
	if p.Builder.Manifest.Engine != EngineHeadless {
		return link, nil
	}
	built, err := p.Builder.ForEntry(ctx, e, "")
	if err != nil {
		return Link{}, err
	}
	link.URL = p.Builder.Manifest.PreviewURL(token, built.View.Entry.URL)
	return link, nil
}

// PreviewURL fills a headless theme's preview URL template: {token} and {path} are query-escaped.
func (m *Manifest) PreviewURL(token, path string) string {
	return strings.NewReplacer("{token}", url.QueryEscape(token), "{path}", url.QueryEscape(path)).Replace(m.Preview)
}

// hidden names the fields of data the token leaves out.
func (p *PreviewHandler) hidden(claims preview.Claims, data json.RawMessage) []string {
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(data, &fields) // data that is not an object is dropped whole by WithoutFields
	var names []string
	for name := range fields {
		if p.Signer.Hides(claims, name) {
			names = append(names, name)
		}
	}
	if fields == nil && len(claims.Hidden) > 0 {
		names = []string{""}
	}
	return names
}

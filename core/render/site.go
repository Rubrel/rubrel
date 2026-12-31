package render

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rubrel/rubrel/core/render/markdown"
	"github.com/rubrel/rubrel/core/render/pagecache"
	"github.com/rubrel/rubrel/core/search"
)

// DefaultDeadline caps a render (ADR 0039): past it the engine's answer no longer matters.
const DefaultDeadline = time.Second

// Site serves the theme's pages: it builds the view, calls the engine, and writes the document. It is
// the only place that decides what a visitor sees when rendering fails (ADR 0038).
type Site struct {
	Builder *Builder
	// Engine renders HTML pages. A headless theme has none: Rubrel then answers Markdown requests only,
	// and its front end serves the pages.
	Engine Engine
	// Markdown answers Accept: text/markdown from the same view (ADR 0022), whatever the engine. Nil
	// serves HTML only.
	Markdown *markdown.Writer
	// Mode is Public on a live site. Preview shows drafts and explains failures; it is for
	// development until signed preview links exist (rendering plan, milestone 11).
	Mode     Mode
	Deadline time.Duration
	// Cache holds the rendered public pages (ADR 0012); nil renders every request. Only public pages
	// are cached, never a preview.
	Cache pagecache.Store
	// Redirects answers the paths that have no page any more; nil answers 404.
	Redirects Redirector
	// Search answers the search page at SearchPath; nil serves none, and a theme without a "search"
	// template has none either.
	Search *search.Service

	nonceOnce sync.Once
	nonceHold string
	// refreshing is taken while a stale page is rebuilt in the background: one at a time.
	refreshing atomic.Bool
}

// placeholder is the nonce a cached page carries until it is served: random per process, so content
// cannot contain it.
func (s *Site) placeholder() string {
	s.nonceOnce.Do(func() { s.nonceHold = "rubrel-nonce-" + rand.Text() })
	return s.nonceHold
}

func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.Builder.Styles.serves(r) {
		s.Builder.Styles.serve(w, r)
		return
	}
	if s.Builder.Assets.serves(r) {
		s.Builder.Assets.serve(w, r)
		return
	}
	nonce := rand.Text()
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self' 'nonce-"+nonce+"'; script-src 'nonce-"+nonce+
		"'; "+s.Builder.fileSources()+"; font-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
	// The same URL answers HTML or Markdown: shared caches must key on Accept.
	h.Add("Vary", "Accept")
	if s.Mode == Preview {
		h.Set("X-Robots-Tag", "noindex")
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.Set("Content-Type", "text/html; charset=utf-8")
		s.writeError(w, r, http.StatusNotFound, errNotGet)
		return
	}
	markdownRequest := s.Markdown != nil && PrefersMarkdown(r.Header.Values("Accept"))
	if languages, locale, ok := s.searches(r); ok {
		s.serveSearch(w, r, languages, locale, nonce, markdownRequest)
		return
	}
	if s.cacheable(r) {
		s.serveCached(w, r, nonce, markdownRequest)
		return
	}
	item, err := s.build(r.Context(), r.URL.Path, nonce, markdownRequest)
	if err != nil {
		h.Set("Content-Type", "text/html; charset=utf-8")
		s.fail(w, r, err)
		return
	}
	s.write(w, item, nonce, "")
}

var (
	errNotGet   = errors.New("only GET and HEAD reach pages")
	errHeadless = errors.New("the theme is headless: its front end serves the pages, Rubrel only their Markdown")
)

// build resolves, renders and assembles the page of a path: the document, or the entry's Markdown. It
// needs the engine only for HTML, so Markdown keeps working when the renderer is down.
func (s *Site) build(ctx context.Context, path, nonce string, markdownRequest bool) (pagecache.Item, error) {
	built, err := s.Builder.Build(ctx, Request{Path: path, Mode: s.Mode, Nonce: nonce})
	status := http.StatusOK
	if errors.Is(err, ErrNotFound) {
		to, code, redirectErr := s.redirected(ctx, path)
		switch {
		case redirectErr != nil:
			return pagecache.Item{}, redirectErr
		case to != "":
			return pagecache.Item{Status: code, ContentType: "text/plain; charset=utf-8", Location: to, Tags: built.Tags.List()}, nil
		case markdownRequest:
			return pagecache.Item{Status: http.StatusNotFound, ContentType: markdownType, Body: []byte(notFoundMarkdown)}, nil
		case s.Builder.Manifest.HasTemplate("404"):
			built.View.Template, built.View.List, status, err = "404", nil, http.StatusNotFound, nil
		}
	}
	if err != nil {
		return pagecache.Item{}, err
	}
	return s.respond(ctx, built, status, markdownRequest)
}

// respond renders a resolved view: the entry's Markdown, or the engine's page inside the document.
func (s *Site) respond(ctx context.Context, built Built, status int, markdownRequest bool) (pagecache.Item, error) {
	// Markdown is the content alone; a page also shows the menus and global content of its template.
	if !markdownRequest || status != http.StatusOK {
		if err := s.Builder.chrome(ctx, &built); err != nil {
			return pagecache.Item{}, err
		}
	}
	tags := built.Tags.List()
	if markdownRequest && status == http.StatusOK {
		text, err := s.viewMarkdown(built)
		if err != nil {
			return pagecache.Item{}, err
		}
		return pagecache.Item{Status: http.StatusOK, ContentType: markdownType, Body: []byte(text), Tags: tags}, nil
	}
	if s.Engine == nil {
		return pagecache.Item{}, fmt.Errorf("%w: %w", ErrNotFound, errHeadless)
	}
	page, err := s.render(ctx, built.View)
	if err != nil {
		return pagecache.Item{}, err
	}
	if page.Status != 0 {
		status = page.Status
	}
	head := s.Builder.headOf(ctx, built)
	head.noindex = head.noindex || status != http.StatusOK
	head.players = len(framesOf(tags)) > 0
	return pagecache.Item{Status: status, ContentType: "text/html; charset=utf-8", Body: s.document(built.View.Locale, page, head, built.View.Styles, built.View.Nonce), Tags: tags}, nil
}

// viewMarkdown is the content of a page. A later page of a term is the rest of its list: its text is on the first.
func (s *Site) viewMarkdown(built Built) (string, error) {
	v := built.View
	switch {
	case v.Entry != nil && (v.List == nil || v.List.PreviousURL == ""):
		text, err := s.entryMarkdown(v.Entry)
		if err != nil {
			return "", err
		}
		return text + aiMarkdown(built.ByAI) + s.relatedMarkdown(v.Related), nil
	case v.List != nil:
		return s.listMarkdown(v.List), nil
	case v.Search != nil:
		return s.searchMarkdown(v.Search), nil
	}
	return "", nil
}

// write sends an item, giving the page the request's nonce in place of the cached placeholder.
func (s *Site) write(w http.ResponseWriter, item pagecache.Item, nonce, cacheState string) {
	h := w.Header()
	h.Set("Content-Type", item.ContentType)
	// Only a page with players may frame them, and only theirs (ADR 0102).
	if frames := framesOf(item.Tags); len(frames) > 0 {
		h.Set("Content-Security-Policy", h.Get("Content-Security-Policy")+"; frame-src "+strings.Join(frames, " "))
	}
	if item.Location != "" {
		h.Set("Location", (&url.URL{Path: item.Location}).String())
	}
	if cacheState != "" {
		h.Set("X-Rubrel-Cache", cacheState)
	}
	w.WriteHeader(item.Status)
	body := item.Body
	if item.ContentType != markdownType {
		// The body is written around each placeholder, not copied to replace it: every hit would
		// otherwise allocate a whole page (ADR 0058).
		placeholder := []byte(s.placeholder())
		for before, after, found := bytes.Cut(body, placeholder); found; before, after, found = bytes.Cut(body, placeholder) {
			_, _ = w.Write(before)
			_, _ = io.WriteString(w, nonce)
			body = after
		}
	}
	_, _ = w.Write(body)
}

const markdownType = "text/markdown; charset=utf-8"

// render calls the engine under the deadline; an engine that overruns it is a timeout, whatever it
// returns.
func (s *Site) render(ctx context.Context, v View) (Page, error) {
	deadline := s.Deadline
	if deadline <= 0 {
		deadline = DefaultDeadline
	}
	ctx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()
	page, err := s.Engine.Render(ctx, v)
	if ctx.Err() != nil {
		return Page{}, fmt.Errorf("%w: %w", ErrTimeout, ctx.Err())
	}
	return page, err
}

// fail maps an error to what the visitor sees: in public mode a short page that says nothing about
// the cause; in preview, the cause, so that a theme author can fix it.
func (s *Site) fail(w http.ResponseWriter, r *http.Request, err error) {
	var block *BlockError
	switch {
	case errors.Is(err, ErrNotFound):
		s.writeError(w, r, http.StatusNotFound, err)
	case errors.Is(err, ErrUnavailable), errors.Is(err, ErrTimeout):
		slog.ErrorContext(r.Context(), "renderer unavailable", "path", r.URL.Path, "error", err)
		w.Header().Set("Retry-After", "5")
		s.writeError(w, r, http.StatusServiceUnavailable, err)
	case errors.As(err, &block):
		slog.ErrorContext(r.Context(), "block failed to render", "path", r.URL.Path, "block", block.BlockID, "type", block.BlockType, "error", block.Cause)
		s.writeError(w, r, http.StatusInternalServerError, err)
	default:
		slog.ErrorContext(r.Context(), "page failed to render", "path", r.URL.Path, "error", err)
		s.writeError(w, r, http.StatusInternalServerError, err)
	}
}

// Public messages: never the cause.
var publicMessages = map[int]string{
	http.StatusNotFound:            "This page does not exist.",
	http.StatusServiceUnavailable:  "This page cannot be shown right now. Please try again in a moment.",
	http.StatusInternalServerError: "This page could not be shown.",
}

func (s *Site) writeError(w http.ResponseWriter, _ *http.Request, status int, err error) {
	message := publicMessages[status]
	if s.Mode == Preview {
		message = previewMessage(status, err)
	}
	page := Page{Head: Head{Title: http.StatusText(status)}, Body: []byte("<main><h1>" + html.EscapeString(http.StatusText(status)) +
		"</h1><p>" + html.EscapeString(message) + "</p></main>")}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(s.document("en", page, pageHead{noindex: true}, s.Builder.stylesView(), ""))
}

func previewMessage(status int, err error) string {
	if status == http.StatusServiceUnavailable {
		return "The site renderer is not responding: " + err.Error()
	}
	return err.Error()
}

// document writes the HTML document around an engine's page. Go owns the head: every value in it is
// escaped here; the body is the engine's, which escapes what it prints.
//
// The generated stylesheet is linked first, so that its layer order is the first the page sees; the
// theme's own stylesheets follow (ADR 0047), then the rules of the page's custom values in one <style>
// carrying the page's nonce (ADR 0042). All come from Go, never from the engine: every engine's pages
// get the same ones.
func (s *Site) document(lang string, p Page, head pageHead, st *StylesView, nonce string) []byte {
	head.noindex = head.noindex || s.Mode == Preview
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="` + html.EscapeString(lang) + `"><head><meta charset="utf-8">`)
	b.WriteString(`<meta name="viewport" content="width=device-width, initial-scale=1">`)
	head.write(&b, p.Head, nonce)
	if st != nil && st.Stylesheet != "" {
		b.WriteString(`<link rel="stylesheet" href="` + html.EscapeString(st.Stylesheet) + `">`)
	}
	for _, sheet := range s.Builder.Assets.Stylesheets() {
		b.WriteString(`<link rel="stylesheet" href="` + html.EscapeString(sheet) + `">`)
	}
	if st != nil && len(st.Custom) > 0 {
		b.WriteString(`<style nonce="` + html.EscapeString(nonce) + `">` + strings.Join(st.Custom, "") + "</style>")
	}
	b.WriteString("</head><body>")
	b.Write(p.Body)
	if s.Mode == Preview {
		b.WriteString(`<script nonce="` + html.EscapeString(nonce) + `">` + previewScript + `</script>`)
	}
	if head.players {
		b.WriteString(`<script nonce="` + html.EscapeString(nonce) + `">` + playerScript + "</script>")
	}
	b.WriteString("</body></html>")
	return []byte(b.String())
}

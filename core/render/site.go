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
	"time"

	"github.com/rubrel/rubrel/core/render/markdown"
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
}

func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	nonce := rand.Text()
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'nonce-"+nonce+"'; script-src 'nonce-"+nonce+
		"'; img-src 'self' data:; font-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
	// The same URL answers HTML or Markdown: shared caches must key on Accept.
	h.Add("Vary", "Accept")
	if s.Mode == Preview {
		h.Set("X-Robots-Tag", "noindex")
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.writeError(w, r, http.StatusNotFound, errNotGet)
		return
	}
	built, err := s.Builder.Build(r.Context(), Request{Path: r.URL.Path, Mode: s.Mode, Nonce: nonce})
	status := http.StatusOK
	if errors.Is(err, ErrNotFound) && s.Builder.Manifest.HasTemplate("404") {
		built.View.Template, status, err = "404", http.StatusNotFound, nil
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if s.Markdown != nil && built.View.Entry != nil && status == http.StatusOK && PrefersMarkdown(r.Header.Values("Accept")) {
		s.writeMarkdown(w, r, built.View)
		return
	}
	if s.Engine == nil {
		s.writeError(w, r, http.StatusNotFound, errHeadless)
		return
	}
	page, err := s.render(r.Context(), built.View)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if page.Status != 0 {
		status = page.Status
	}
	w.WriteHeader(status)
	_, _ = w.Write(document(built.View.Locale, page, s.Mode == Preview))
}

var (
	errNotGet   = errors.New("only GET and HEAD reach pages")
	errHeadless = errors.New("the theme is headless: its front end serves the pages, Rubrel only their Markdown")
)

// writeMarkdown answers with the entry's Markdown. It needs no engine, so it keeps working when the
// renderer is down.
func (s *Site) writeMarkdown(w http.ResponseWriter, r *http.Request, v View) {
	text, err := s.Markdown.Fields(v.Entry.Fields)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if text != "" {
		text += "\n"
	}
	_, _ = io.WriteString(w, text)
}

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
	w.WriteHeader(status)
	_, _ = w.Write(document("en", page, s.Mode == Preview))
}

func previewMessage(status int, err error) string {
	if status == http.StatusServiceUnavailable {
		return "The site renderer is not responding: " + err.Error()
	}
	return err.Error()
}

// document writes the HTML document around an engine's page. Go owns the head: every value in it is
// escaped here; the body is the engine's, which escapes what it prints.
func document(lang string, p Page, noindex bool) []byte {
	var b bytes.Buffer
	b.WriteString(`<!doctype html><html lang="` + html.EscapeString(lang) + `"><head><meta charset="utf-8">`)
	b.WriteString(`<meta name="viewport" content="width=device-width, initial-scale=1">`)
	b.WriteString("<title>" + html.EscapeString(p.Head.Title) + "</title>")
	for _, m := range p.Head.Meta {
		b.WriteString(`<meta name="` + html.EscapeString(m.Name) + `" content="` + html.EscapeString(m.Content) + `">`)
	}
	if noindex {
		b.WriteString(`<meta name="robots" content="noindex">`)
	}
	b.WriteString("</head><body>")
	b.Write(p.Body)
	b.WriteString("</body></html>")
	return b.Bytes()
}

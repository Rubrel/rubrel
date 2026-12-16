package seo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/render"
)

// maxPath bounds the paths of a redirect.
const maxPath = 512

// reserved are the first segments the server answers itself: a redirect from them would never run.
var reserved = []string{"api", "admin", "preview", "mcp", "ready", "robots.txt", "sitemap.xml", "sitemaps", "llms.txt"}

// Redirect sends an old address to another one of the same site.
type Redirect struct {
	// ID is "manual-<n>" for a redirect a person wrote, "moved-<n>" for one made when a published
	// slug changed.
	ID   string
	From string
	To   string
	// Status is 301 (moved for good) or 302 (for now).
	Status    int
	CreatedAt time.Time
}

// Automatic reports a redirect the server made itself.
func (r Redirect) Automatic() bool { return strings.HasPrefix(r.ID, movedPrefix) }

const (
	manualPrefix = "manual-"
	movedPrefix  = "moved-"
)

// Move is a published entry that left an address and is online at another one of its collection.
type Move struct {
	ID         int64
	URLPattern string
	// FromLocale and FromSlug are where it was, ToLocale and ToSlug where it is.
	FromLocale, FromSlug, ToLocale, ToSlug string
	CreatedAt                              time.Time
}

// redirect computes the two paths of a move from the collection's URL pattern as it is now; false
// when the collection has no pages, or both ends are the same address.
func (m Move) redirect(languages content.Locales) (Redirect, bool) {
	pattern, ok := render.ParsePattern(m.URLPattern)
	if !ok {
		return Redirect{}, false
	}
	from := pattern.PathIn(languages, content.Entry{Locale: m.FromLocale, Slug: m.FromSlug})
	to := pattern.PathIn(languages, content.Entry{Locale: m.ToLocale, Slug: m.ToSlug})
	if from == to {
		return Redirect{}, false
	}
	return Redirect{ID: movedPrefix + strconv.FormatInt(m.ID, 10), From: from, To: to,
		Status: http.StatusMovedPermanently, CreatedAt: m.CreatedAt}, true
}

// LocalPath reports whether p is a path of this site that is safe in a Location header: it starts
// with one slash, and holds nothing a browser could read as another host (a second slash, a
// backslash, a space or a control character, which browsers strip) nor a query or fragment.
func LocalPath(p string) bool {
	return len(p) <= maxPath && strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "//") &&
		!strings.ContainsAny(p, `\?#`) &&
		!strings.ContainsFunc(p, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}

func checkRedirect(r Redirect) error {
	first, _, _ := strings.Cut(strings.TrimPrefix(r.From, "/"), "/")
	switch {
	case !LocalPath(r.From) || !LocalPath(r.To):
		return fmt.Errorf("%w: both addresses must be paths of this site, such as /blog/post", ErrInvalid)
	case r.From == "/" || slices.Contains(reserved, first):
		return fmt.Errorf("%w: the server answers %s itself, so it cannot be redirected", ErrInvalid, r.From)
	case r.From == r.To:
		return fmt.Errorf("%w: a page cannot redirect to itself", ErrInvalid)
	case r.Status != http.StatusMovedPermanently && r.Status != http.StatusFound:
		return fmt.Errorf("%w: the status must be 301 or 302", ErrInvalid)
	}
	return nil
}

// Redirects lists the redirects written by hand, then those made by slug changes, newest first.
func (s *Service) Redirects(ctx context.Context) ([]Redirect, error) {
	out, err := s.Store.Redirects(ctx)
	if err != nil {
		return nil, err
	}
	moves, err := s.Store.Moves(ctx)
	if err != nil {
		return nil, err
	}
	languages, err := s.languages(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range moves {
		if r, ok := m.redirect(languages); ok {
			out = append(out, r)
		}
	}
	return out, nil
}

// AddRedirect stores a redirect written by hand. A zero status is 301. Redirects never chain: one
// whose target is itself redirected, or whose source is another one's target, is a conflict.
func (s *Service) AddRedirect(ctx context.Context, r Redirect) (Redirect, error) {
	if r.Status == 0 {
		r.Status = http.StatusMovedPermanently
	}
	if err := checkRedirect(r); err != nil {
		return Redirect{}, err
	}
	event := audit.New(ctx, content.ActorOf(ctx), "redirects.create", r.From)
	event.Detail, _ = json.Marshal(map[string]any{"to": r.To, "status": r.Status}) // always encodes
	return s.Store.AddRedirect(ctx, r, event)
}

// DeleteRedirect removes a redirect by its ID, whichever kind it is.
func (s *Service) DeleteRedirect(ctx context.Context, id string) error {
	remove, number := s.Store.DeleteRedirect, strings.TrimPrefix(id, manualPrefix)
	if moved, ok := strings.CutPrefix(id, movedPrefix); ok {
		remove, number = s.Store.DeleteMove, moved
	}
	n, err := strconv.ParseInt(number, 10, 64)
	if err != nil {
		return ErrNotFound
	}
	return remove(ctx, n, audit.New(ctx, content.ActorOf(ctx), "redirects.delete", id))
}

// Redirect returns where the path now is, and the status to send it with; "" when there is nothing
// to redirect. The server asks only for a path with no page, so a redirect never hides one. The
// target comes from the store or from an entry's own address, never from the request.
func (s *Service) Redirect(ctx context.Context, path string) (string, int, error) {
	if !LocalPath(path) {
		return "", 0, nil
	}
	r, found, err := s.Store.RedirectFrom(ctx, path)
	if err != nil || found {
		return r.To, r.Status, err
	}
	collections, err := s.Store.Collections(ctx)
	if err != nil {
		return "", 0, err
	}
	languages, err := s.languages(ctx)
	if err != nil {
		return "", 0, err
	}
	for _, c := range collections {
		to, status, err := s.moved(ctx, languages, c, path)
		if err != nil || to != "" {
			return to, status, err
		}
	}
	return "", 0, nil
}

// moved returns where the entry that had the path in a collection is now, "" when none did.
func (s *Service) moved(ctx context.Context, languages content.Locales, c content.Collection, path string) (string, int, error) {
	pattern, ok := render.ParsePattern(c.URLPattern)
	if !ok {
		return "", 0, nil
	}
	params, ok := pattern.Route(languages, path)
	if !ok {
		return "", 0, nil
	}
	move, found, err := s.Store.MoveFrom(ctx, c.Handle, params["locale"], params["slug"])
	if err != nil || !found {
		return "", 0, err
	}
	if r, ok := move.redirect(languages); ok && LocalPath(r.To) {
		return r.To, r.Status, nil
	}
	return "", 0, nil
}

package seo

import (
	"context"
	"encoding/json"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
)

// Page is a published entry as the sitemap and llms.txt list it.
type Page struct {
	// Group is the translation group of the entry, "" for one never translated.
	Group                    string
	Collection, Locale, Slug string
	// Title is the entry's "title" field, "" without one.
	Title      string
	SEO        content.SEO
	ModifiedAt time.Time
}

// Listing is a collection that has published entries in a locale.
type Listing struct {
	Collection, Locale string
}

// Store is what this package needs of the database. Every write appends its audit event in the same
// transaction (ADR 0013).
type Store interface {
	// Settings returns the stored settings document, nil when none was saved.
	Settings(ctx context.Context) (json.RawMessage, error)
	SaveSettings(ctx context.Context, settings json.RawMessage, ev audit.Event) error

	// Redirects lists the redirects written by hand, by source.
	Redirects(ctx context.Context) ([]Redirect, error)
	// AddRedirect returns ErrConflict for a source already redirected, or a chain.
	AddRedirect(ctx context.Context, r Redirect, ev audit.Event) (Redirect, error)
	DeleteRedirect(ctx context.Context, id int64, ev audit.Event) error
	RedirectFrom(ctx context.Context, path string) (Redirect, bool, error)

	// Moves lists the old addresses of entries that are online elsewhere, newest first, and MoveFrom
	// finds one.
	Moves(ctx context.Context) ([]Move, error)
	MoveFrom(ctx context.Context, collection, locale, slug string) (Move, bool, error)
	DeleteMove(ctx context.Context, id int64, ev audit.Event) error

	Collections(ctx context.Context) ([]content.Collection, error)
	// Locales reads the languages of the site, the zero value when none were chosen (ADR 0091).
	Locales(ctx context.Context) (content.Locales, error)
	// Alternates lists what Pages would, of the translation groups only.
	Alternates(ctx context.Context, collections, groups []string) ([]Page, error)
	// Pages lists the published entries of the collections that search engines may list (no noindex,
	// no canonical address elsewhere), by collection then most recently published first.
	Pages(ctx context.Context, collections []string, offset, limit int) ([]Page, error)
	// CountPages counts what Pages lists.
	CountPages(ctx context.Context, collections []string) (int, error)
	// Listings tells which collections have published entries, in which locales.
	Listings(ctx context.Context, collections []string) ([]Listing, error)
}

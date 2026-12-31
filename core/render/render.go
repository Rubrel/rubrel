// Package render is the rendering interface of ADR 0007 and ADR 0038: engines are pure functions of
// a View that Go resolves beforehand. An engine never reads the database, the network or the clock;
// it returns a Page, and Go assembles the document around it, chooses what the visitor sees when it
// fails, and records the cache tags (ADR 0012).
package render

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Engine renders a resolved view. Every engine returns the errors below and nothing else meaningful:
// the caller, never the engine, decides what the visitor sees.
type Engine interface {
	Render(ctx context.Context, v View) (Page, error)
}

// EngineFunc adapts a function to Engine.
type EngineFunc func(ctx context.Context, v View) (Page, error)

// Render calls f.
func (f EngineFunc) Render(ctx context.Context, v View) (Page, error) { return f(ctx, v) }

var (
	// ErrNoTemplate: the theme declares no template for the page (a theme bug).
	ErrNoTemplate = errors.New("no template")
	// ErrUnavailable: the engine cannot run now (process down, pool full).
	ErrUnavailable = errors.New("renderer unavailable")
	// ErrTimeout: the engine did not answer before the deadline.
	ErrTimeout = errors.New("render timed out")
)

// BlockError reports a block whose component failed, with its id and type.
type BlockError struct {
	BlockID   string
	BlockType string
	Cause     error
}

func (e *BlockError) Error() string {
	return fmt.Sprintf("block %s (%s) failed to render: %v", e.BlockID, e.BlockType, e.Cause)
}

func (e *BlockError) Unwrap() error { return e.Cause }

// Mode tells a public page from a preview. Nothing personal is in a public view, so equal views give
// equal pages and can be cached.
type Mode string

const (
	Public  Mode = "public"
	Preview Mode = "preview"
)

// View is everything a page shows, resolved by Go. It is plain JSON: the same value feeds every
// engine, the cross-rendering tests and headless front ends.
type View struct {
	Theme    ThemeRef `json:"theme"`
	Template string   `json:"template"`
	Locale   string   `json:"locale"`
	Mode     Mode     `json:"mode"`
	// Nonce is the page's CSP nonce, for the engine's own <style> and <script> elements.
	Nonce string     `json:"nonce"`
	Site  SiteView   `json:"site"`
	Entry *EntryView `json:"entry,omitempty"`
	// List is what a home or index page lists.
	List *ListView `json:"list,omitempty"`
	// Related are the entries close to Entry, when its collection shows them (F-RECH-03): those an editor
	// pinned, then the closest ones.
	Related []ListItem `json:"related,omitempty"`
	// Styles is what the page needs of the theme's styles outside its blocks; Go writes it into the
	// head. Nil when the theme has none.
	Styles *StylesView `json:"styles,omitempty"`
	// Search is what the search page shows (F-RECH-02).
	Search *SearchView `json:"search,omitempty"`
	// Languages are the languages the page can be read in, its own included; none when it has one only.
	Languages []LanguageLink `json:"languages,omitempty"`
	// Menus and Globals are those the template declares, by handle (F-CONT-07): the published links of
	// each menu, and the published fields of each global.
	Menus   map[string][]MenuItem      `json:"menus,omitempty"`
	Globals map[string]json.RawMessage `json:"globals,omitempty"`
}

// ThemeRef names the theme and its version; both are part of the page cache key (ADR 0012).
type ThemeRef struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// SiteView holds the site-wide values a page may show.
type SiteView struct {
	DefaultLocale string `json:"defaultLocale"`
}

// EntryView is the entry a page shows. Fields is the entry's data as stored, block tree included.
type EntryView struct {
	ID            string          `json:"id"`
	Collection    string          `json:"collection"`
	Slug          string          `json:"slug"`
	Locale        string          `json:"locale"`
	Status        string          `json:"status"`
	SchemaVersion int             `json:"schemaVersion"`
	URL           string          `json:"url"`
	Fields        json.RawMessage `json:"fields"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
}

// Page is what an engine returns. Go writes the document around it.
type Page struct {
	// Status is the HTTP status; 0 means 200.
	Status int
	Head   Head
	// Body is the HTML of the page's body. Engines escape every value they print.
	Body []byte
}

// Head is the part of the document head an engine controls.
type Head struct {
	Title string
	Meta  []Meta
}

// Meta is one <meta name content> element; Go escapes both.
type Meta struct {
	Name    string
	Content string
}

// Package wpimport brings a WordPress site into Rubrel (F-IMP-01, F-IMP-02, ADR 0084): posts, pages and
// custom post types, their taxonomies and terms, media, authors, ACF fields and the old addresses, read
// from a WXR export file or from the site's REST API.
//
// A Source reads WordPress and knows nothing of Rubrel; the Service plans what the reading holds and
// writes it through the same services every other surface uses, as the person who asked: the content
// service decides what they may create, the media service decodes every file, the outgoing guard
// decides what may be fetched. Everything arrives as a draft, and nothing here can publish. A run can be
// repeated: what already came is found again in the map of sources and left as it is.
package wpimport

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrInvalid is a source that cannot be read, or a request that cannot be followed.
	ErrInvalid = errors.New("wpimport: invalid")
	// ErrBusy is a second run asked for while one is going.
	ErrBusy = errors.New("wpimport: a run is already going")
)

// Source is WordPress as read from a file or from the REST API. Walk may be called more than once.
type Source interface {
	// Site names the WordPress site, as its host: two sources that name the same site share a map.
	Site() string
	// Walk reads authors, terms, then every item, in the order the source holds them.
	Walk(ctx context.Context, v Visitor) error
}

// Visitor receives what a Source reads. A nil function ignores that kind. An error stops the walk.
type Visitor struct {
	Author func(Author) error
	Term   func(Term) error
	Item   func(Item) error
}

// Author is a WordPress user as an export or the REST API tells of them: public facts only. Passwords,
// roles and private data are neither read nor wanted.
type Author struct {
	ID, Login, Name, Email string
}

// Term is a category, a tag or a term of a custom taxonomy.
type Term struct {
	ID, Taxonomy, Slug, Name, Description string
	// Parent is the slug of the parent term in the same taxonomy, "" for none.
	Parent string
}

// TermRef is a term an item carries. The name is only used when the source declared no such term.
type TermRef struct {
	Taxonomy, Slug, Name string
}

// Item is a post, a page, a custom post or an attachment.
type Item struct {
	ID string
	// Type is the post type: "post", "page", a custom one, or "attachment".
	Type string
	// Status is WordPress's: publish, draft, pending, private, future, trash...
	Status string
	Title  string
	Slug   string
	// Content is the HTML of the body, with the comments that delimit blocks when the source keeps them.
	Content string
	Excerpt string
	// Link is the item's address on the old site.
	Link string
	// Date is when it was published, or written when it is not.
	Date time.Time
	// Modified is when it last changed.
	Modified time.Time
	// Parent is the ID of the parent item, "" for none.
	Parent string
	// Author is the display name of the author, "" when the source does not say.
	Author string
	// Terms are the categories, tags and other terms it carries.
	Terms []TermRef
	// Fields are the ACF fields, by name: typed when the source is JSON, text when it is an export.
	Fields map[string]any
	// Featured is the ID of the featured image.
	Featured string
	// Protected says the item was behind a password at the source.
	Protected bool
	// SEOTitle and SEODescription are what an SEO plugin said, when it said it.
	SEOTitle, SEODescription string

	// URL, Alt and MIME describe an attachment: where its file is and what it shows.
	URL, Alt, MIME string
}

// Limits are the bounds on what a source may make the server read or hold.
type Limits struct {
	// MaxFile is the largest export file read, in bytes.
	MaxFile int64
	// MaxItems is how many items one run reads.
	MaxItems int
	// MaxItemBytes is the most text one item may hold, and so memory a parser keeps for one.
	MaxItemBytes int
	// MaxMedia is the largest file downloaded, in bytes.
	MaxMedia int64
	// MaxPage is the largest page of the REST API read, in bytes.
	MaxPage int64
	// MaxPages is how many pages of one listing the REST reader follows.
	MaxPages int
}

// DefaultLimits suit a site of a few thousand items.
func DefaultLimits() Limits {
	return Limits{MaxFile: 512 << 20, MaxItems: 50_000, MaxItemBytes: 8 << 20, MaxMedia: 32 << 20, MaxPage: 16 << 20, MaxPages: 1000}
}

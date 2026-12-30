// Package points declares the extension points of the core (ADR 0017, ADR 0100): what a module may change,
// refuse or replace. The events are in core/events. Adding, renaming or removing one is a change of the
// public API.
//
// The services know nothing of this package: they take plain functions, which cmd/rubrel makes of the
// points.
package points

import (
	"time"

	"github.com/rubrel/rubrel/core/extension"
	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/search"
)

// PageMeta is the title and the description of an entry's page, for search engines and shared links. What
// the entry says of itself is the value to start from; empty, the theme's title stays. Pages are cached
// until their content changes, so the answer must depend on the page only.
var PageMeta = extension.DeclareFilter[render.EntryMeta, render.EntryPage]("page.meta",
	"The title and description an entry's page gives to search engines and shared links.")

// Publication is an entry that a person who may publish it is about to put online.
type Publication struct {
	ID, Collection, Locale, Slug string
	Revision                     int
	// Data is the entry's fields, a JSON object.
	Data string
	// At is when it goes online if that is later, zero for now. It is not intercepted again then.
	At time.Time
}

// Publish is the publication of an entry, now or scheduled, from any surface. It comes after the checks of
// permission and content, inside the transaction and with the entry locked: be quick, and write nothing to
// the same entry.
var Publish = extension.DeclareInterceptor[Publication]("entry.publish",
	"Putting an entry online, now or at a later time.")

// SearchIndex finds the published entries that match a text. The core decides which collections and
// fields the caller may search, and an index must keep to them.
var SearchIndex = extension.DeclareService[search.Index]("search.index",
	"Finds the published entries that match a text; PostgreSQL by default.")

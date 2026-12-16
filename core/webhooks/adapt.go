package webhooks

import "github.com/rubrel/rubrel/core/content"

// FromChange tells what a write of the content service means to a webhook, and whether it means
// anything: a change of a collection's model, or an entry moved through a stage nobody asked about, does not.
func FromChange(c content.Change) (Notice, bool) {
	n := Notice{Collection: c.Collection, ID: c.EntryID, Slug: c.Slug, Locale: c.Locale}
	switch {
	case c.EntryID == "":
		return Notice{}, false
	case c.Action == "entries.delete":
		n.Event = EntryDeleted
	case c.Action == "entries.unpublish" || c.Offline:
		n.Event = EntryUnpublished
	default:
		event, ok := byAction[c.Action]
		n.Event = event
		return n, ok
	}
	return n, true
}

var byAction = map[string]Event{
	"entries.create":  EntryCreated,
	"entries.update":  EntryUpdated,
	"entries.publish": EntryPublished,
	"entries.submit":  EntryReviewRequested,
	"entries.return":  EntryReviewReturned,
}

// FromAsset does the same for the media library's audit action and asset ID.
func FromAsset(action, id string) (Notice, bool) {
	event, ok := map[string]Event{
		"assets.create": MediaCreated, "assets.update": MediaUpdated, "assets.delete": MediaDeleted,
		"assets.rights_expiring": MediaRightsExpiring,
	}[action]
	return Notice{Event: event, ID: id}, ok
}

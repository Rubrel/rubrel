package webhooks

import (
	"testing"

	"github.com/rubrel/rubrel/core/content"
)

func TestChangesBecomeEvents(t *testing.T) {
	entry := func(action string, offline bool) content.Change {
		return content.Change{Collection: "articles", EntryID: "e1", Slug: "hello", Locale: "en", Action: action, Offline: offline}
	}
	cases := []struct {
		change content.Change
		event  Event
		ok     bool
	}{
		{entry("entries.create", false), EntryCreated, true},
		{entry("entries.update", false), EntryUpdated, true},
		{entry("entries.publish", false), EntryPublished, true},
		{entry("entries.unpublish", true), EntryUnpublished, true},
		{entry("entries.archive", true), EntryUnpublished, true},
		{entry("entries.delete", false), EntryDeleted, true},
		{entry("entries.delete", true), EntryDeleted, true},
		{entry("entries.submit", false), EntryReviewRequested, true},
		{entry("entries.return", false), EntryReviewReturned, true},
		{entry("entries.schedule", false), "", false},
		{entry("entries.archive", false), "", false},
		{entry("entries.schedule.failed", false), "", false},
		{content.Change{Collection: "articles", Action: ""}, "", false},
		{content.Change{Collection: "articles", Listing: true}, "", false},
	}
	for _, c := range cases {
		n, ok := FromChange(c.change)
		if ok != c.ok || n.Event != c.event {
			t.Errorf("FromChange(%+v) = %+v, %v; want %s, %v", c.change, n, ok, c.event, c.ok)
		}
		if ok && (n.Collection != "articles" || n.ID != "e1" || n.Slug != "hello" || n.Locale != "en") {
			t.Errorf("FromChange(%+v) lost what the entry is: %+v", c.change, n)
		}
	}
	for action, event := range map[string]Event{"assets.create": MediaCreated, "assets.update": MediaUpdated, "assets.delete": MediaDeleted} {
		if n, ok := FromAsset(action, "a1"); !ok || n.Event != event || n.ID != "a1" || n.Collection != "" {
			t.Errorf("FromAsset(%s) = %+v, %v", action, n, ok)
		}
	}
	if _, ok := FromAsset("assets.reindex", "a1"); ok {
		t.Error("an action nobody asked about became an event")
	}
}

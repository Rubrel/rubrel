package main

import (
	"context"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/events"
	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/render"
)

// contentChanged is what follows a committed write of content (ADR 0088), in this order: the cached
// pages that showed it are purged (ADR 0012), then the search forgets its answers (ADR 0076), then the
// webhooks queue their deliveries (ADR 0077). The first two come before the writer is answered, so that
// what they read next is current.
func contentChanged(pages interface{ Purge(...string) int }, answers interface{ Purge() }, notify func(content.Change)) func(context.Context, content.Change) {
	return events.ContentChanged.To(foundation.NewEvents(
		events.ContentChanged.Listen(func(_ context.Context, c content.Change) error {
			pages.Purge(render.ChangeTags(c)...)
			return nil
		}),
		events.ContentChanged.Listen(func(context.Context, content.Change) error {
			answers.Purge()
			return nil
		}),
		events.ContentChanged.Listen(func(_ context.Context, c content.Change) error {
			notify(c)
			return nil
		}),
	))
}

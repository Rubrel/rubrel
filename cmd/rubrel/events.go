package main

import (
	"context"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/events"
	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/render"
)

// localesChanged is what follows a change of the site's languages: every page may have another address
// or other alternates, so every cached one goes, and the search forgets its answers (ADR 0091).
func localesChanged(pages interface{ Purge(...string) int }, answers interface{ Purge() }, modules ...foundation.Listener) func(context.Context, content.Locales) {
	return events.LocalesChanged.To(foundation.NewEvents(append([]foundation.Listener{
		events.LocalesChanged.Listen(func(context.Context, content.Locales) error {
			pages.Purge(render.TagCollections, render.TagSite)
			return nil
		}),
		events.LocalesChanged.Listen(func(context.Context, content.Locales) error {
			answers.Purge()
			return nil
		}),
	}, modules...)...))
}

// importPaths gives the importer the address of an entry, in the site's languages.
func importPaths(service *content.Service) func(pattern, slug, locale string) (string, bool) {
	return func(pattern, slug, locale string) (string, bool) {
		languages, err := service.Locales(context.Background())
		if err != nil {
			return "", false
		}
		return render.PathOf(languages, pattern, slug, locale)
	}
}

// contentChanged is what follows a committed write of content (ADR 0088), in this order: the cached
// pages that showed it are purged (ADR 0012), then the search forgets its answers (ADR 0076), then the
// webhooks queue their deliveries (ADR 0077), then the modules are told (ADR 0100). The first two come before the writer is answered, so that
// what they read next is current.
func contentChanged(pages interface{ Purge(...string) int }, answers interface{ Purge() }, notify func(content.Change), modules ...foundation.Listener) func(context.Context, content.Change) {
	return events.ContentChanged.To(foundation.NewEvents(append([]foundation.Listener{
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
	}, modules...)...))
}

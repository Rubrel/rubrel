package main

import (
	"context"
	"errors"
	"fmt"

	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/extension"
	"github.com/rubrel/rubrel/core/extension/points"
	"github.com/rubrel/rubrel/core/help"
	"github.com/rubrel/rubrel/core/modules"
	"github.com/rubrel/rubrel/core/render"
)

// siteModules are the modules this site adds to the server (ADR 0100), in the order they run at equal
// priority. Import a module's package and list it here, then build. It does nothing until an administrator
// accepts it.
func siteModules() []extension.Module { return nil }

// installed are the modules of the server, with the help texts of the core and of those that run.
type installed struct {
	core  modules.Core
	host  *extension.Host
	help  *help.Registry
	admin *extension.Administration
}

// newModules registers the modules of the core and of the site, and runs those an administrator accepted.
func newModules(ctx context.Context, db *database.Pool, site []extension.Module) (installed, error) {
	texts := help.NewCoreRegistry()
	core := modules.New()
	host, err := extension.NewHost(extension.Config{Core: core.List(), Modules: site, Help: texts, Audit: authpg.NewStore(db)})
	if err != nil {
		return installed{}, fmt.Errorf("the modules cannot be registered:\n%w", err)
	}
	admin := &extension.Administration{Host: host, Store: postgres.NewExtensions(db)}
	return installed{core, host, texts, admin}, admin.Load(ctx)
}

// guardPublication asks the modules before an entry goes online. What a module refuses is a conflict, told
// in its own words; a module that fails is an internal error, told in the logs.
func guardPublication(modules *extension.Host) content.PublicationGuard {
	return func(ctx context.Context, e content.Entry, t content.Transition, publish func() error) error {
		err := points.Publish.Run(ctx, modules, points.Publication{ID: e.ID, Collection: e.Collection, Locale: e.Locale,
			Slug: e.Slug, Revision: e.Revision, Data: string(e.Data), At: t.PublishAt}, publish)
		var refusal *extension.Refusal
		if errors.As(err, &refusal) {
			return fmt.Errorf("%w: %s (%s)", content.ErrConflict, refusal.Reason, refusal.Module)
		}
		return err
	}
}

// entryMeta lets the modules change what an entry's page says of itself.
func entryMeta(modules *extension.Host) func(context.Context, render.EntryMeta, render.EntryPage) render.EntryMeta {
	return func(ctx context.Context, m render.EntryMeta, page render.EntryPage) render.EntryMeta {
		return points.PageMeta.Apply(ctx, modules, m, page)
	}
}

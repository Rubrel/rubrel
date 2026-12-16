package api

import (
	"context"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/render"
)

// Spec: F-CONT-07, ADR 0055: a published menu with its links resolved, for a front end of its own.
// A menu is edited as the one entry of its collection, through the entry routes.

// GetMenuInput names a menu.
type GetMenuInput struct {
	Menu   string `path:"menu" doc:"Handle of the menu."`
	Locale string `query:"locale" maxLength:"35" doc:"Locale; the default locale answers when this one has no menu."`
}

// MenuOutput is a menu as the public site shows it.
type MenuOutput struct {
	Body struct {
		Items []render.MenuItem `json:"items"`
	}
}

// GetMenu returns a published menu. It takes the permission to read the menu, and leaves out the
// links to entries the caller may not read.
func (h *Handlers) GetMenu(ctx context.Context, in *GetMenuInput) (*MenuOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Menu, capability.Read)); err != nil {
		return nil, err
	}
	locale := in.Locale
	if locale == "" {
		languages, err := h.content.Locales(ctx)
		if err != nil {
			return nil, Problem(ctx, err)
		}
		locale = languages.Default
	}
	items, found, err := render.Menu(ctx, h.content, render.MenuQuery{
		Menu: in.Menu, Locale: locale,
		MayLink: func(collection string) bool {
			return h.authz.Authorize(ctx, entriesPermission(collection, capability.Read)) == nil
		},
	}, &render.Tags{})
	switch {
	case err != nil:
		return nil, Problem(ctx, err)
	case !found:
		return nil, Problem(ctx, problem.New(problem.NotFound, ""))
	}
	out := &MenuOutput{}
	out.Body.Items = append([]render.MenuItem{}, items...)
	return out, nil
}

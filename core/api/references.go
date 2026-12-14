package api

import (
	"context"

	"github.com/rubrel/rubrel/core/capability"
)

// Spec: F-CONT-08: where an entry is used.

// Referrer is an entry that points to another one.
type Referrer struct {
	Collection string `json:"collection"`
	ID         string `json:"id"`
	Slug       string `json:"slug"`
	Title      string `json:"title,omitempty"`
}

// UsedInOutput lists where an entry is used.
type UsedInOutput struct {
	Body struct {
		Entries []Referrer `json:"entries" doc:"Entries pointing to this one, in their working or published copy, that you may read."`
		Others  int        `json:"others" doc:"How many more point to it that you may not see, or beyond the first hundred."`
	}
}

// UsedIn lists the entries that point to an entry.
func (h *Handlers) UsedIn(ctx context.Context, in *EntryPath) (*UsedInOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Read)); err != nil {
		return nil, err
	}
	usage, err := h.content.UsedIn(ctx, in.Collection, in.ID)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &UsedInOutput{}
	out.Body.Entries, out.Body.Others = []Referrer{}, usage.Others
	for _, r := range usage.Entries {
		out.Body.Entries = append(out.Body.Entries, Referrer{Collection: r.Collection, ID: r.ID, Slug: r.Slug, Title: r.Title})
	}
	return out, nil
}

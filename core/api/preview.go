package api

import (
	"context"
	"time"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/problem"
)

// PreviewLink is a signed, short-lived way to see an entry's draft in the site's theme (ADR 0041).
type PreviewLink struct {
	Token     string
	URL       string
	ExpiresAt time.Time
}

// Previewer makes preview links. The render package implements it.
type Previewer interface {
	Link(ctx context.Context, e content.Entry) (PreviewLink, error)
}

// EntryPreview is a preview link as the API returns it.
type EntryPreview struct {
	URL       string    `json:"url" doc:"Where the device preview opens the draft: this server's /preview/ page, or the headless front end's preview URL."`
	ExpiresAt time.Time `json:"expires_at" doc:"The link works until then, and only while the entry is unchanged: refresh after an edit."`
}

// EntryPreviewOutput returns a preview link.
type EntryPreviewOutput struct {
	Body EntryPreview
}

// CreateEntryPreviewInput names the entry to preview.
type CreateEntryPreviewInput struct {
	EntryPath
}

// CreateEntryPreview signs a preview link for an entry as it is now. Whoever may read the entry may
// preview it: the link shows what a read already shows, drafts included, and nothing else. A caller
// limited to published content gets no link, which would show the working copy.
func (h *Handlers) CreateEntryPreview(ctx context.Context, in *CreateEntryPreviewInput) (*EntryPreviewOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Read)); err != nil {
		return nil, err
	}
	if content.PublishedOnly(ctx) {
		return nil, Problem(ctx, content.ErrNotFound)
	}
	if h.previews == nil {
		return nil, Problem(ctx, problem.New(problem.NotFound, "this site has no theme to preview with"))
	}
	e, err := h.content.Entry(ctx, in.Collection, in.ID)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	link, err := h.previews.Link(ctx, e)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	return &EntryPreviewOutput{Body: EntryPreview{URL: link.URL, ExpiresAt: link.ExpiresAt}}, nil
}

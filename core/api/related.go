package api

import (
	"context"
	"encoding/json"

	"github.com/rubrel/rubrel/core/capability"
)

// Spec: F-RECH-03, ADR-0093: the entries related to an entry.

// ListRelatedInput names an entry and how many related ones to return.
type ListRelatedInput struct {
	EntryPath
	Limit int `query:"limit" default:"6" minimum:"1" maximum:"20" doc:"How many to return at most."`
}

// RelatedEntry is an entry related to another one.
type RelatedEntry struct {
	Collection  string `json:"collection"`
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Locale      string `json:"locale"`
	Title       string `json:"title,omitempty"`
	Online      bool   `json:"online" doc:"A version of it is published."`
	Reason      string `json:"reason" enum:"pinned,terms,similar" doc:"Why it is here: an editor pinned it, it shares classification terms, or it resembles the entry."`
	PinnedID    string `json:"pinned_id,omitempty" doc:"The ID under _related.pinned that led here, when that is the reason: this entry may be a translation of it."`
	SharedTerms int    `json:"shared_terms,omitempty" doc:"How many classification terms both entries have, when that is the reason."`
}

// ListRelatedOutput lists the related entries, the closest first.
type ListRelatedOutput struct {
	Body struct {
		Entries []RelatedEntry `json:"entries" doc:"The entries pinned under _related come first, in their order; none that _related excludes. Empty when the collection does not show related entries."`
	}
}

// ListRelated lists the entries related to an entry, as the caller may read them.
func (h *Handlers) ListRelated(ctx context.Context, in *ListRelatedInput) (*ListRelatedOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Read)); err != nil {
		return nil, err
	}
	list, err := h.content.Related(ctx, in.Collection, in.ID, in.Limit)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &ListRelatedOutput{}
	out.Body.Entries = make([]RelatedEntry, 0, len(list.Entries))
	for _, r := range list.Entries {
		var fields struct {
			Title string `json:"title"`
		}
		_ = json.Unmarshal(r.Entry.Data, &fields) // a title that is not a string is not shown
		out.Body.Entries = append(out.Body.Entries, RelatedEntry{
			Collection: r.Entry.Collection, ID: r.Entry.ID, Slug: r.Entry.Slug, Locale: r.Entry.Locale, Title: fields.Title,
			Online: r.Entry.Publication.PublishedRevision > 0, Reason: string(r.Reason), PinnedID: r.PinnedID, SharedTerms: r.SharedTerms,
		})
	}
	return out, nil
}

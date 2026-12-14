package api

import (
	"context"
	"encoding/json"
	"time"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
)

// Entry is an entry as the API returns it. With a sparse fieldset (fields=), only the requested
// fields are present; id always is.
type Entry struct {
	ID            string          `json:"id"`
	Collection    string          `json:"collection,omitempty"`
	SchemaVersion int             `json:"schema_version,omitempty" doc:"Schema version the data was validated against."`
	Slug          string          `json:"slug,omitempty"`
	Locale        string          `json:"locale,omitempty"`
	Status        string          `json:"status,omitempty"`
	Data          json.RawMessage `json:"data,omitempty" doc:"The entry's fields, described by the collection's JSON Schema."`
	CreatedAt     *time.Time      `json:"created_at,omitempty"`
	UpdatedAt     *time.Time      `json:"updated_at,omitempty"`
}

func entryOf(e content.Entry, fields content.Fields) Entry {
	out := Entry{ID: e.ID, Data: e.Data}
	if fields.Includes("collection") { // only without a sparse fieldset
		out.Collection, out.SchemaVersion = e.Collection, e.SchemaVersion
	}
	out.Slug = when(fields.Includes("slug"), e.Slug)
	out.Locale = when(fields.Includes("locale"), e.Locale)
	out.Status = when(fields.Includes("status"), e.Status)
	if fields.Includes("created_at") {
		out.CreatedAt = &e.CreatedAt
	}
	if fields.Includes("updated_at") {
		out.UpdatedAt = &e.UpdatedAt
	}
	return out
}

func when(included bool, value string) string {
	if included {
		return value
	}
	return ""
}

// ListEntriesInput holds the ADR 0011 query parameters, passed to the service unparsed: the service
// owns the grammar, so REST and MCP accept exactly the same queries.
type ListEntriesInput struct {
	CollectionPath
	Filter   string `query:"filter" doc:"JSON object: {\"field\": {\"op\": value}}. Operators: eq, ne, in, contains, gt, gte, lt, lte, between, near, exists; combinators: and, or, not. A bare value means eq. At most 20 conditions."`
	Fields   string `query:"fields" doc:"Comma-separated sparse fieldset; id is always returned."`
	Sort     string `query:"sort" doc:"Comma-separated sortable fields (created_at, updated_at, slug), - first for descending. At most 3. Default: -created_at."`
	Include  string `query:"include" doc:"Comma-separated relation paths, at most 3 levels deep."`
	Locale   string `query:"locale" doc:"BCP 47 tag: only entries in this locale."`
	PageSize int    `query:"page[size]" doc:"Entries per page, 1 to 100. Default: 20."`
	After    string `query:"page[after]" doc:"Opaque cursor from the previous page's page.next."`
}

// ListEntriesOutput is one page of entries.
type ListEntriesOutput struct {
	Body struct {
		Entries []Entry  `json:"entries"`
		Page    PageInfo `json:"page"`
	}
}

// PageInfo locates a page in a list.
type PageInfo struct {
	Next string `json:"next,omitempty" doc:"Cursor of the next page (page[after]), absent on the last page."`
}

// ListEntries lists the entries of a collection (ADR 0011).
func (h *Handlers) ListEntries(ctx context.Context, in *ListEntriesInput) (*ListEntriesOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Read)); err != nil {
		return nil, err
	}
	page, err := h.content.Entries(ctx, in.Collection, content.QueryParams{
		Filter: in.Filter, Fields: in.Fields, Sort: in.Sort, Include: in.Include, Locale: in.Locale, PageSize: in.PageSize, After: in.After,
	})
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &ListEntriesOutput{}
	out.Body.Entries = make([]Entry, 0, len(page.Entries))
	for _, e := range page.Entries {
		out.Body.Entries = append(out.Body.Entries, entryOf(e, page.Fields))
	}
	out.Body.Page.Next = page.Next
	return out, nil
}

// EntryPath names an entry in the path.
type EntryPath struct {
	CollectionPath
	ID string `path:"id" doc:"Entry ID."`
}

// GetEntryInput reads one entry.
type GetEntryInput struct {
	EntryPath
	Fields string `query:"fields" doc:"Comma-separated sparse fieldset; id is always returned."`
}

// EntryOutput returns one entry.
type EntryOutput struct {
	Body Entry
}

// GetEntry returns an entry of a collection.
func (h *Handlers) GetEntry(ctx context.Context, in *GetEntryInput) (*EntryOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Read)); err != nil {
		return nil, err
	}
	fields, err := h.content.Fields(ctx, in.Collection, in.Fields)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	e, err := h.content.Entry(ctx, in.Collection, in.ID)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	return &EntryOutput{Body: entryOf(fields.Project(e), fields)}, nil
}

// EntryBody is what a client writes.
type EntryBody struct {
	Slug   string          `json:"slug,omitempty" doc:"Lowercase slug, unique per collection and locale. Required on creation; absent on update keeps it."`
	Locale string          `json:"locale,omitempty" doc:"BCP 47 tag. Default: en on creation; absent on update keeps it."`
	Data   json.RawMessage `json:"data" doc:"The entry's fields, validated against the collection's current JSON Schema."`
}

// CreateEntryInput creates an entry.
type CreateEntryInput struct {
	CollectionPath
	Body EntryBody
}

// CreateEntry creates a draft entry, validated against the collection's current schema.
func (h *Handlers) CreateEntry(ctx context.Context, in *CreateEntryInput) (*EntryOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Create)); err != nil {
		return nil, err
	}
	if err := h.checkStyles(ctx, nil, in.Body.Data); err != nil {
		return nil, err
	}
	e, err := h.content.CreateEntry(ctx, content.Entry{Collection: in.Collection, Slug: in.Body.Slug, Locale: in.Body.Locale, Data: in.Body.Data})
	if err != nil {
		return nil, Problem(ctx, err)
	}
	return &EntryOutput{Body: entryOf(e, content.Fields{})}, nil
}

// UpdateEntryInput replaces an entry's data.
type UpdateEntryInput struct {
	EntryPath
	Body EntryBody
}

// UpdateEntry replaces an entry's data, validated against the collection's current schema.
func (h *Handlers) UpdateEntry(ctx context.Context, in *UpdateEntryInput) (*EntryOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Update)); err != nil {
		return nil, err
	}
	var stored content.Entry
	if h.styles != nil {
		var err error
		if stored, err = h.content.Entry(ctx, in.Collection, in.ID); err != nil {
			return nil, Problem(ctx, err)
		}
	}
	if err := h.checkStyles(ctx, stored.Data, in.Body.Data); err != nil {
		return nil, err
	}
	e, err := h.content.UpdateEntry(ctx, content.Entry{Collection: in.Collection, ID: in.ID, Slug: in.Body.Slug, Locale: in.Body.Locale, Data: in.Body.Data})
	if err != nil {
		return nil, Problem(ctx, err)
	}
	return &EntryOutput{Body: entryOf(e, content.Fields{})}, nil
}

// DeleteEntry moves an entry to the trash.
func (h *Handlers) DeleteEntry(ctx context.Context, in *EntryPath) (*struct{}, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Delete)); err != nil {
		return nil, err
	}
	if err := h.content.DeleteEntry(ctx, in.Collection, in.ID); err != nil {
		return nil, Problem(ctx, err)
	}
	return nil, nil
}

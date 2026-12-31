package api

import (
	"context"
	"encoding/json"
	"time"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/styles"
)

// Entry is an entry as the API returns it. With a sparse fieldset (fields=), only the requested
// fields are present; id always is.
type Entry struct {
	ID            string          `json:"id"`
	Collection    string          `json:"collection,omitempty"`
	SchemaVersion int             `json:"schema_version,omitempty" doc:"Schema version the data was validated against."`
	Slug          string          `json:"slug,omitempty"`
	Locale        string          `json:"locale,omitempty"`
	Outdated      bool            `json:"outdated,omitempty" doc:"A translation whose source got new text after it. Comes with locale."`
	Status        string          `json:"status,omitempty"`
	Data          json.RawMessage `json:"data,omitempty" doc:"The entry's fields, described by the collection's JSON Schema."`
	CreatedAt     *time.Time      `json:"created_at,omitempty"`
	UpdatedAt     *time.Time      `json:"updated_at,omitempty"`
	Resolved      *ResolvedStyles `json:"resolved,omitempty" doc:"Present with resolve=styles: the classes, ids and CSS values the theme resolves from the data's style attributes. The data itself is always as stored."`
	Publication
}

// Publication is where an entry stands in the publication workflow (ADR 0044). With a sparse fieldset,
// only when it names status.
type Publication struct {
	Revision           int        `json:"revision,omitempty" doc:"Revision of the data returned."`
	PublishedRevision  int        `json:"published_revision,omitempty" doc:"Revision the public sees; absent while the entry is offline."`
	PublishedAt        *time.Time `json:"published_at,omitempty"`
	PublishAt          *time.Time `json:"publish_at,omitempty" doc:"When the scheduled revision goes online."`
	UnpublishAt        *time.Time `json:"unpublish_at,omitempty" doc:"When the entry goes offline."`
	UnpublishedChanges bool       `json:"has_unpublished_changes,omitempty" doc:"The entry is online with an older revision than this one."`
}

// ResolvedStyles is what resolve=styles adds to an entry (ADR 0042, docs/specs/Block-styles.md section 5).
type ResolvedStyles struct {
	Stylesheet string              `json:"stylesheet" doc:"The theme's stylesheet, at a content-hashed URL on this server: it gives the classes their CSS."`
	CSS        string              `json:"css,omitempty" doc:"The rules of the entry's custom values, each once; the page carries them in a style element with its nonce."`
	Blocks     []styles.BlockStyle `json:"blocks" doc:"The blocks with a style, in document order."`
}

func entryOf(e content.Entry, fields content.Fields) Entry {
	out := Entry{ID: e.ID, Data: e.Data}
	if fields.Includes("collection") { // only without a sparse fieldset
		out.Collection, out.SchemaVersion = e.Collection, e.SchemaVersion
	}
	if fields.Includes("status") {
		out.Publication = Publication{
			Revision: e.Revision, PublishedRevision: e.Publication.PublishedRevision, PublishedAt: e.Publication.PublishedAt,
			PublishAt: e.Publication.PublishAt, UnpublishAt: e.Publication.UnpublishAt, UnpublishedChanges: e.HasUnpublishedChanges(),
		}
	}
	out.Slug = when(fields.Includes("slug"), e.Slug)
	out.Locale = when(fields.Includes("locale"), e.Locale)
	out.Outdated = fields.Includes("locale") && e.Outdated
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
	Sort     string `query:"sort" doc:"Comma-separated sortable fields, - first for descending. At most 3. They are created_at, updated_at, slug, the fields the collection's model marks as indexed (single values), _position (the order editors gave) and _tree (the depth-first order of a tree, alone). Default: the collection's sort mode: -created_at, _position or _tree."`
	Include  string `query:"include" doc:"Comma-separated relation paths: reference fields of the collection, each followed by a field of the entries it points to, at most 3 levels deep (author.company). The entries they lead to come once each in included, filtered by the caller's permissions."`
	Locale   string `query:"locale" doc:"BCP 47 tag: only entries in this locale."`
	Resolve  string `query:"resolve" doc:"Comma-separated: styles adds each entry's resolved block styles (classes, ids, CSS values) beside its stored data."`
	PageSize int    `query:"page[size]" doc:"Entries per page, 1 to 100. Default: 20."`
	After    string `query:"page[after]" doc:"Opaque cursor from the previous page's page.next."`
}

// ListEntriesOutput is one page of entries.
type ListEntriesOutput struct {
	Body struct {
		Entries  []Entry  `json:"entries"`
		Included []Entry  `json:"included,omitempty" doc:"With include: the entries the relation paths lead to, each once. The entries hold the IDs; this is where to read them."`
		Page     PageInfo `json:"page"`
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
		Filter: in.Filter, Fields: in.Fields, Sort: in.Sort, Include: in.Include, Locale: in.Locale, Resolve: in.Resolve, PageSize: in.PageSize, After: in.After,
	})
	if err != nil {
		return nil, Problem(ctx, err)
	}
	if page.Resolve.Styles && h.styles == nil {
		return nil, Problem(ctx, errNoThemeStyles())
	}
	out := &ListEntriesOutput{}
	out.Body.Entries = make([]Entry, 0, len(page.Entries))
	for _, e := range page.Entries {
		entry := entryOf(e, page.Fields)
		if err := h.resolveStyles(ctx, &entry, page.Resolve); err != nil {
			return nil, err
		}
		out.Body.Entries = append(out.Body.Entries, entry)
	}
	for _, e := range page.Included {
		out.Body.Included = append(out.Body.Included, entryOf(e, content.Fields{}))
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
	Fields  string `query:"fields" doc:"Comma-separated sparse fieldset; id is always returned."`
	Resolve string `query:"resolve" doc:"Comma-separated: styles adds the entry's resolved block styles (classes, ids, CSS values) beside its stored data."`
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
	resolve, err := content.ParseResolve(in.Resolve)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	e, err := h.content.Entry(ctx, in.Collection, in.ID)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	entry := entryOf(fields.Project(e), fields)
	if err := h.resolveStyles(ctx, &entry, resolve); err != nil {
		return nil, err
	}
	return &EntryOutput{Body: entry}, nil
}

// A problem carries the request it answers, so each request makes its own.
func errNoThemeStyles() error {
	return problem.New(problem.NotFound, "this site has no theme styles to resolve")
}

// resolveStyles adds the resolved styles of an entry's blocks when the request asked for them. It reads
// the entry's data as stored, so a sparse fieldset that leaves the documents out resolves nothing.
func (h *Handlers) resolveStyles(ctx context.Context, e *Entry, resolve content.Resolve) error {
	if !resolve.Styles {
		return nil
	}
	if h.styles == nil {
		return Problem(ctx, errNoThemeStyles())
	}
	resolved := h.styles.ResolveData(e.Data)
	e.Resolved = &ResolvedStyles{Stylesheet: h.sheet.URL(), CSS: resolved.CSS, Blocks: resolved.Blocks}
	if e.Resolved.Blocks == nil {
		e.Resolved.Blocks = []styles.BlockStyle{}
	}
	return nil
}

// EntryBody is what a client writes.
type EntryBody struct {
	Slug   string          `json:"slug,omitempty" doc:"Lowercase slug, unique per collection and locale. Required on creation; absent on update keeps it."`
	Locale string          `json:"locale,omitempty" doc:"BCP 47 tag. Default on creation: the site's default language; absent on update keeps it."`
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
	Body struct {
		EntryBody
		Revision int `json:"revision,omitempty" minimum:"1" doc:"The revision the data was edited from: the update answers 409, and writes nothing, if the entry changed since. Absent replaces whatever is stored."`
	}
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
	e, err := h.content.UpdateEntryIf(ctx, content.Entry{Collection: in.Collection, ID: in.ID, Slug: in.Body.Slug, Locale: in.Body.Locale, Data: in.Body.Data},
		content.Expect{Revision: in.Body.Revision})
	if err != nil {
		return nil, Problem(ctx, err)
	}
	return &EntryOutput{Body: entryOf(e, content.Fields{})}, nil
}

// DeleteEntryInput names the entry to move to the trash.
type DeleteEntryInput struct {
	EntryPath
	Confirm string `query:"confirm" enum:"references" doc:"references: delete even though other entries point to this one."`
}

// DeleteEntry moves an entry to the trash. A referenced entry is a 409 until the deletion is confirmed.
func (h *Handlers) DeleteEntry(ctx context.Context, in *DeleteEntryInput) (*struct{}, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Delete)); err != nil {
		return nil, err
	}
	var options []content.DeleteOption
	if in.Confirm != "" {
		options = append(options, content.Confirmed())
	}
	if err := h.content.DeleteEntry(ctx, in.Collection, in.ID, options...); err != nil {
		return nil, Problem(ctx, err)
	}
	return nil, nil
}

// ReorderInput places entries by hand (F-CONT-01, ADR 0078, ADR 0082).
type ReorderInput struct {
	CollectionPath
	Body struct {
		IDs []string `json:"ids" maxItems:"1000" doc:"The entries to place, in order (at least one): the first takes position 1. In a tree, the children of one parent. Entries not named keep their position and come after."`
	}
}

// ReorderEntries gives entries the order of a list. It is for collections sorted by hand or as a tree,
// and needs the permission to update every entry of the collection.
func (h *Handlers) ReorderEntries(ctx context.Context, in *ReorderInput) (*struct{}, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Update)); err != nil {
		return nil, err
	}
	if err := h.content.Reorder(ctx, in.Collection, in.Body.IDs); err != nil {
		return nil, Problem(ctx, err)
	}
	return nil, nil
}

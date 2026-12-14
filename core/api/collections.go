package api

import (
	"context"
	"encoding/json"
	"time"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/styles"
)

// Handlers serves the API from the content service. Their inputs and outputs follow the HTTP
// adapter's conventions through struct tags only: path, query, Body.
type Handlers struct {
	content  *content.Service
	authz    capability.Authorizer
	styles   *styles.Config
	sheet    styles.Stylesheet
	previews Previewer
	media    *media.Service
	delivery *media.Delivery
}

// HandlerOption configures the handlers.
type HandlerOption func(*Handlers)

// WithStyles turns on the guard of block styles (ADR 0042): a write is checked against the theme's
// configuration, and custom values and additional classes need the `styles.manage` permission. Without
// it, no theme is loaded and the style attributes of blocks are not checked. The same configuration
// answers `resolve=styles` and GET /theme/styles.
func WithStyles(config *styles.Config) HandlerOption {
	return func(h *Handlers) {
		h.styles = config
		if config != nil {
			h.sheet = styles.Generate(config)
		}
	}
}

// WithPreviews turns on preview links (ADR 0041). Without it, the route answers 404.
func WithPreviews(p Previewer) HandlerOption { return func(h *Handlers) { h.previews = p } }

// NewHandlers returns the API handlers. A nil authz denies every request (ADR 0013).
func NewHandlers(service *content.Service, authz capability.Authorizer, options ...HandlerOption) *Handlers {
	if authz == nil {
		authz = DenyAll{}
	}
	h := &Handlers{content: service, authz: authz}
	for _, o := range options {
		o(h)
	}
	return h
}

// Collection is a collection as the API returns it.
type Collection struct {
	Handle        string          `json:"handle" doc:"Unique slug of the collection."`
	Name          string          `json:"name"`
	URLPattern    string          `json:"url_pattern,omitempty" doc:"Where entries are published, such as /blog/{slug}."`
	Icon          string          `json:"icon,omitempty"`
	Sort          string          `json:"sort" doc:"date, manual or tree."`
	SchemaVersion int             `json:"schema_version" doc:"Current version of the collection's JSON Schema."`
	Schema        json.RawMessage `json:"schema,omitempty" doc:"Current JSON Schema of the entries' data (single collection only)."`
	ReadOnly      []string        `json:"read_only_fields,omitempty" doc:"Fields you may read but not write (single collection only)."`
	CanPublish    bool            `json:"can_publish,omitempty" doc:"You may publish its entries, your own at least (single collection only)."`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

func collectionOf(c content.Collection) Collection {
	return Collection{
		Handle: c.Handle, Name: c.Name, URLPattern: c.URLPattern, Icon: c.Icon, Sort: string(c.Sort),
		SchemaVersion: c.SchemaVersion, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

// CollectionPath names a collection in the path.
type CollectionPath struct {
	Collection string `path:"collection" doc:"Handle of the collection."`
}

// CollectionOutput returns one collection.
type CollectionOutput struct {
	Body Collection
}

// ListCollectionsInput has no parameter.
type ListCollectionsInput struct{}

// ListCollectionsOutput lists the collections.
type ListCollectionsOutput struct {
	Body struct {
		Collections []Collection `json:"collections"`
	}
}

// ListCollections lists every collection, by handle.
func (h *Handlers) ListCollections(ctx context.Context, _ *ListCollectionsInput) (*ListCollectionsOutput, error) {
	if err := h.authorize(ctx, readSchema); err != nil {
		return nil, err
	}
	all, err := h.content.Collections(ctx)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &ListCollectionsOutput{}
	out.Body.Collections = make([]Collection, 0, len(all))
	for _, c := range all {
		out.Body.Collections = append(out.Body.Collections, collectionOf(c))
	}
	return out, nil
}

// GetCollection returns a collection with its current schema.
func (h *Handlers) GetCollection(ctx context.Context, in *CollectionPath) (*CollectionOutput, error) {
	if err := h.authorize(ctx, readSchema); err != nil {
		return nil, err
	}
	return h.collectionWithSchema(ctx, in.Collection)
}

func (h *Handlers) collectionWithSchema(ctx context.Context, handle string) (*CollectionOutput, error) {
	c, err := h.content.Collection(ctx, handle)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	rev, err := h.content.CurrentSchema(ctx, handle)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &CollectionOutput{Body: collectionOf(c)}
	// Hidden fields do not exist for the caller (ADR 0013). Whoever manages the schema gets all of it:
	// a redacted one, sent back, would drop them.
	out.Body.Schema = rev.Schema
	if h.authz.Authorize(ctx, manageSchema) != nil {
		out.Body.Schema = content.VisibleSchema(ctx, handle, rev.Schema)
	}
	out.Body.ReadOnly = content.ReadOnlyFields(ctx, handle)
	out.Body.CanPublish = h.authz.Authorize(ctx, entriesPermission(handle, capability.Publish)) == nil
	return out, nil
}

// CreateCollectionInput creates a collection.
type CreateCollectionInput struct {
	Body struct {
		Handle     string          `json:"handle" doc:"Unique lowercase slug, used in URLs."`
		Name       string          `json:"name"`
		URLPattern string          `json:"url_pattern,omitempty"`
		Icon       string          `json:"icon,omitempty"`
		Sort       string          `json:"sort,omitempty" doc:"date (default), manual or tree."`
		Schema     json.RawMessage `json:"schema" doc:"JSON Schema 2020-12 of the entries' data; it becomes version 1."`
	}
}

// CreateCollection creates a collection (F-CONT-01).
func (h *Handlers) CreateCollection(ctx context.Context, in *CreateCollectionInput) (*CollectionOutput, error) {
	if err := h.authorize(ctx, manageSchema); err != nil {
		return nil, err
	}
	b := in.Body
	c := content.Collection{Handle: b.Handle, Name: b.Name, URLPattern: b.URLPattern, Icon: b.Icon, Sort: content.SortMode(b.Sort)}
	if _, err := h.content.CreateCollection(ctx, c, b.Schema); err != nil {
		return nil, Problem(ctx, err)
	}
	return h.collectionWithSchema(ctx, b.Handle)
}

// UpdateCollectionInput changes a collection's settings; an absent field keeps its value.
type UpdateCollectionInput struct {
	CollectionPath
	Body struct {
		Name       *string `json:"name,omitempty"`
		URLPattern *string `json:"url_pattern,omitempty"`
		Icon       *string `json:"icon,omitempty"`
		Sort       *string `json:"sort,omitempty"`
	}
}

// UpdateCollection changes a collection's name, URL pattern, icon or sort mode.
func (h *Handlers) UpdateCollection(ctx context.Context, in *UpdateCollectionInput) (*CollectionOutput, error) {
	if err := h.authorize(ctx, manageSchema); err != nil {
		return nil, err
	}
	c, err := h.content.Collection(ctx, in.Collection)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	b := in.Body
	c.Name, c.URLPattern, c.Icon = orKeep(b.Name, c.Name), orKeep(b.URLPattern, c.URLPattern), orKeep(b.Icon, c.Icon)
	c.Sort = content.SortMode(orKeep(b.Sort, string(c.Sort)))
	if _, err := h.content.UpdateCollection(ctx, c); err != nil {
		return nil, Problem(ctx, err)
	}
	return h.collectionWithSchema(ctx, in.Collection)
}

func orKeep(v *string, stored string) string {
	if v == nil {
		return stored
	}
	return *v
}

// DeleteCollection deletes an empty collection; a collection with entries is a 409.
func (h *Handlers) DeleteCollection(ctx context.Context, in *CollectionPath) (*struct{}, error) {
	if err := h.authorize(ctx, manageSchema); err != nil {
		return nil, err
	}
	if err := h.content.DeleteCollection(ctx, in.Collection); err != nil {
		return nil, Problem(ctx, err)
	}
	return nil, nil
}

// ReviseSchemaInput publishes a new version of a collection's schema.
type ReviseSchemaInput struct {
	CollectionPath
	Body struct {
		BasedOn int             `json:"based_on" doc:"Schema version the change was made from; a stale version is a 409."`
		Schema  json.RawMessage `json:"schema" doc:"The new JSON Schema 2020-12."`
	}
}

// ReviseSchema publishes a new schema version (F-CONT-09). Existing entries keep their version.
func (h *Handlers) ReviseSchema(ctx context.Context, in *ReviseSchemaInput) (*CollectionOutput, error) {
	if err := h.authorize(ctx, manageSchema); err != nil {
		return nil, err
	}
	if _, err := h.content.ReviseSchema(ctx, in.Collection, in.Body.BasedOn, in.Body.Schema); err != nil {
		return nil, Problem(ctx, err)
	}
	return h.collectionWithSchema(ctx, in.Collection)
}

package api

import (
	"context"
	"encoding/json"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/embeds"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/search"
	"github.com/rubrel/rubrel/core/seo"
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
	seo      *seo.Service
	embeds   *embeds.Service
	search   *search.Service
	palette  Capabilities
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
	Handle         string          `json:"handle" doc:"Unique slug of the collection."`
	Name           string          `json:"name"`
	URLPattern     string          `json:"url_pattern,omitempty" doc:"Where entries are published, such as /blog/{slug}."`
	Icon           string          `json:"icon,omitempty"`
	Sort           string          `json:"sort" doc:"date, manual or tree."`
	Kind           string          `json:"kind,omitempty" doc:"global or menu; absent for a collection of entries."`
	Classification bool            `json:"classification,omitempty" doc:"A collection of terms others point to (F-CONT-06)."`
	Related        bool            `json:"related,omitempty" doc:"Its entries show related entries (F-RECH-03)."`
	SchemaVersion  int             `json:"schema_version" doc:"Current version of the collection's JSON Schema."`
	Schema         json.RawMessage `json:"schema,omitempty" doc:"Current JSON Schema of the entries' data (single collection only)."`
	Model          *model.Model    `json:"model,omitempty" doc:"The fields of the current schema, field sets included, without those hidden from you (single collection only)."`
	Definition     *model.Model    `json:"definition,omitempty" doc:"The model as written, to edit it; for whoever manages the schema (single collection only)."`
	ReadOnly       []string        `json:"read_only_fields,omitempty" doc:"Fields you may read but not write (single collection only)."`
	CanPublish     bool            `json:"can_publish,omitempty" doc:"You may publish its entries, your own at least (single collection only)."`
	CanCreate      bool            `json:"can_create,omitempty" doc:"You may create entries in it (single collection only)."`
	CanDelete      bool            `json:"can_delete,omitempty" doc:"You may delete its entries, your own at least (single collection only)."`
	CanReorder     bool            `json:"can_reorder,omitempty" doc:"Its sort mode is manual or tree and you may update every entry, so you may place them (single collection only)."`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

func collectionOf(c content.Collection) Collection {
	return Collection{
		Handle: c.Handle, Name: c.Name, URLPattern: c.URLPattern, Icon: c.Icon, Sort: string(c.Sort), Kind: string(c.Kind), Classification: c.Classification, Related: c.Related,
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

// ListCollections lists the collections the caller may know of, by handle.
func (h *Handlers) ListCollections(ctx context.Context, _ *ListCollectionsInput) (*ListCollectionsOutput, error) {
	refused := h.authorize(ctx, readSchema)
	// A signed-in person or their token gets what they work on, possibly nothing. An anonymous request
	// and a public token learn nothing, not even what exists.
	if _, known := auth.PrincipalFrom(ctx); refused != nil && (!known || content.PublishedOnly(ctx)) {
		return nil, refused
	}
	all, err := h.content.Collections(ctx)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &ListCollectionsOutput{}
	out.Body.Collections = make([]Collection, 0, len(all))
	for _, c := range all {
		if refused == nil || h.worksOn(ctx, c.Handle) {
			out.Body.Collections = append(out.Body.Collections, collectionOf(c))
		}
	}
	return out, nil
}

// GetCollection returns a collection with its current schema.
func (h *Handlers) GetCollection(ctx context.Context, in *CollectionPath) (*CollectionOutput, error) {
	if err := h.authorize(ctx, readSchema); err != nil && !h.worksOn(ctx, in.Collection) {
		return nil, err
	}
	return h.collectionWithSchema(ctx, in.Collection)
}

// worksOn reports whether the caller reads the entries of a collection. Whoever does needs its name and
// the fields they may see to edit them, without reading the schema at large (ADR 0013).
func (h *Handlers) worksOn(ctx context.Context, handle string) bool {
	return !content.PublishedOnly(ctx) && h.authz.Authorize(ctx, entriesPermission(handle, capability.Read)) == nil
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
	definition, err := h.content.Definition(ctx, handle)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out.Body.Schema = rev.Schema
	if h.authz.Authorize(ctx, manageSchema) != nil {
		out.Body.Schema = content.VisibleSchema(ctx, handle, rev.Schema)
		definition.Fields = definition.Fields.Without(content.HiddenFields(ctx, handle))
	} else {
		out.Body.Definition = &definition.Source
	}
	out.Body.Model = &definition.Fields
	out.Body.ReadOnly = content.ReadOnlyFields(ctx, handle)
	may := func(action capability.Action) bool {
		return h.authz.Authorize(ctx, entriesPermission(handle, action)) == nil
	}
	out.Body.CanPublish, out.Body.CanCreate, out.Body.CanDelete = may(capability.Publish), may(capability.Create), may(capability.Delete)
	out.Body.CanReorder = h.content.CanReorder(ctx, c)
	return out, nil
}

// CreateCollectionInput creates a collection.
type CreateCollectionInput struct {
	Body struct {
		Handle         string          `json:"handle" doc:"Unique lowercase slug, used in URLs."`
		Name           string          `json:"name"`
		URLPattern     string          `json:"url_pattern,omitempty"`
		Icon           string          `json:"icon,omitempty"`
		Sort           string          `json:"sort,omitempty" doc:"date (default), manual or tree."`
		Classification bool            `json:"classification,omitempty" doc:"A collection of terms others point to; default roles read all of it."`
		Related        bool            `json:"related,omitempty" doc:"Show related entries: those pinned by editors, then those sharing classification terms."`
		Kind           string          `json:"kind,omitempty" enum:"global,menu" doc:"Global content or a menu: one entry per locale. A menu takes no schema."`
		Schema         json.RawMessage `json:"schema,omitempty" doc:"JSON Schema 2020-12 of the entries' data; it becomes version 1. Give it or model."`
		Model          *model.Model    `json:"model,omitempty" doc:"The fields as a content model, compiled into the schema."`
	}
}

// CreateCollection creates a collection (F-CONT-01).
func (h *Handlers) CreateCollection(ctx context.Context, in *CreateCollectionInput) (*CollectionOutput, error) {
	if err := h.authorize(ctx, manageSchema); err != nil {
		return nil, err
	}
	b := in.Body
	c := content.Collection{Handle: b.Handle, Name: b.Name, URLPattern: b.URLPattern, Icon: b.Icon, Sort: content.SortMode(b.Sort), Classification: b.Classification, Related: b.Related, Kind: content.Kind(b.Kind)}
	schema := b.Schema
	if b.Model != nil {
		compiled, err := h.content.CompileModel(ctx, *b.Model)
		if err != nil {
			return nil, Problem(ctx, err)
		}
		schema = compiled
	}
	if _, err := h.content.CreateCollection(ctx, c, schema); err != nil {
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
		Related    *bool   `json:"related,omitempty" doc:"Show related entries: those pinned by editors, then those sharing classification terms."`
	}
}

// UpdateCollection changes a collection's name, URL pattern, icon, sort mode or related entries.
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
	c.Sort, c.Related = content.SortMode(orKeep(b.Sort, string(c.Sort))), orKeep(b.Related, c.Related)
	if _, err := h.content.UpdateCollection(ctx, c); err != nil {
		return nil, Problem(ctx, err)
	}
	return h.collectionWithSchema(ctx, in.Collection)
}

func orKeep[T any](v *T, stored T) T {
	if v == nil {
		return stored
	}
	return *v
}

// DeleteCollection deletes an empty collection; a collection with entries is a 409.
func (h *Handlers) DeleteCollection(ctx context.Context, in *CollectionPath) (*struct{}, error) {
	return h.deleteSchema(ctx, in.Collection, h.content.DeleteCollection)
}

// deleteSchema removes a definition on behalf of a schema manager.
func (h *Handlers) deleteSchema(ctx context.Context, handle string, del func(context.Context, string) error) (*struct{}, error) {
	if err := h.authorize(ctx, manageSchema); err != nil {
		return nil, err
	}
	if err := del(ctx, handle); err != nil {
		return nil, Problem(ctx, err)
	}
	return nil, nil
}

// ReviseSchemaInput publishes a new version of a collection's schema.
type ReviseSchemaInput struct {
	CollectionPath
	Body struct {
		BasedOn    int                 `json:"based_on" doc:"Schema version the change was made from; a stale version is a 409."`
		Schema     json.RawMessage     `json:"schema" doc:"The new JSON Schema 2020-12."`
		Migrations []content.Migration `json:"migrations,omitempty" doc:"What becomes of the stored data the change would lose."`
	}
}

// ReviseSchema publishes a new schema version (F-CONT-09). Entries no migration rewrites keep their
// version; a change that would lose stored data is a 409.
func (h *Handlers) ReviseSchema(ctx context.Context, in *ReviseSchemaInput) (*CollectionOutput, error) {
	return h.changeSchema(ctx, in.Collection, func() (content.SchemaRevision, error) {
		return h.content.ReviseSchema(ctx, in.Collection, in.Body.BasedOn, in.Body.Schema, in.Body.Migrations...)
	})
}

// changeSchema authorizes a change of schema, makes it and returns the collection after it.
func (h *Handlers) changeSchema(ctx context.Context, collection string, change func() (content.SchemaRevision, error)) (*CollectionOutput, error) {
	if err := h.authorize(ctx, manageSchema); err != nil {
		return nil, err
	}
	if _, err := change(); err != nil {
		return nil, Problem(ctx, err)
	}
	return h.collectionWithSchema(ctx, collection)
}

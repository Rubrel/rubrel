package api

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/problem"
)

// The ⌘K palette runs capabilities (F-RECH-01, F-IA-06, ADR 0056). It lists the capabilities of the
// registry exposed to the palette surface that the caller may use, and runs one. Running goes through
// the registry's Invoke with the same Authorizer as every route of the API, into the same service
// methods (own scope, field rules, workflow, audit log): the palette can never do what the caller
// could not do through the API. It is for people: a site agent has its own surfaces (ADR 0016).

// Capabilities returns the capability registry as it now is; entrycapability.Catalog implements it.
type Capabilities interface {
	Registry(ctx context.Context) (*capability.Registry, error)
}

// WithPalette turns on GET /palette/capabilities and POST /palette/run. Without it they answer 404.
func WithPalette(c Capabilities) HandlerOption { return func(h *Handlers) { h.palette = c } }

// PaletteCommand is a capability the caller may run from the palette.
type PaletteCommand struct {
	ID             string   `json:"id" doc:"The capability's identifier, such as articles.publish."`
	Title          string   `json:"title"`
	TitleKey       string   `json:"title_key" doc:"Translation key of the title; the English title is its default."`
	Description    string   `json:"description"`
	DescriptionKey string   `json:"description_key"`
	Collection     string   `json:"collection,omitempty" doc:"The collection it acts on."`
	Required       []string `json:"required" doc:"The input properties it needs, such as id and revision."`
	ReadOnly       bool     `json:"read_only"`
	Destructive    bool     `json:"destructive" doc:"Running it needs confirm: true."`
}

// ListPaletteInput lists the capabilities, of one collection or of all.
type ListPaletteInput struct {
	Collection string `query:"collection" doc:"Only the capabilities of this collection."`
}

// ListPaletteOutput is what the caller may run from the palette.
type ListPaletteOutput struct {
	Body struct {
		Capabilities []PaletteCommand `json:"capabilities"`
	}
}

// RunPaletteInput runs one capability.
type RunPaletteInput struct {
	Body struct {
		Capability string          `json:"capability" minLength:"1" maxLength:"64" doc:"The identifier of a capability of the list."`
		Input      json.RawMessage `json:"input,omitempty" doc:"Its input, an object that matches the schema of the capability."`
		Confirm    bool            `json:"confirm,omitempty" doc:"The person confirmed. Needed by the capabilities listed as destructive, which answer 422 without it."`
	}
}

// RunPaletteOutput is what the capability answered.
type RunPaletteOutput struct {
	Body struct {
		Capability string          `json:"capability"`
		Result     json.RawMessage `json:"result" doc:"The output of the capability."`
	}
}

// paletteRegistry returns the registry, or the problem that says why not.
func (h *Handlers) paletteRegistry(ctx context.Context) (*capability.Registry, error) {
	if h.palette == nil {
		return nil, Problem(ctx, problem.New(problem.NotFound, ""))
	}
	registry, err := h.palette.Registry(ctx)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	return registry, nil
}

// agent reports whether a site agent makes the request.
func agent(ctx context.Context) bool {
	p, ok := auth.PrincipalFrom(ctx)
	return ok && p.AuditActor().Kind == audit.Agent
}

// mayRun reports whether the caller holds the capability's permission, and the error to answer if not.
func (h *Handlers) mayRun(ctx context.Context, c *capability.Capability) error {
	var refusal error
	for _, p := range c.Permissions() {
		err := h.authz.Authorize(ctx, p)
		if err == nil {
			return nil
		}
		if refusal == nil {
			refusal = err
		}
	}
	return refusal
}

// ListPalette lists the capabilities the caller may run.
func (h *Handlers) ListPalette(ctx context.Context, in *ListPaletteInput) (*ListPaletteOutput, error) {
	registry, err := h.paletteRegistry(ctx)
	if err != nil {
		return nil, err
	}
	out := &ListPaletteOutput{}
	out.Body.Capabilities = []PaletteCommand{}
	if agent(ctx) {
		return out, nil
	}
	for _, c := range registry.ExposedTo(capability.Palette) {
		err := h.mayRun(ctx, c)
		if errors.Is(err, ErrUnauthenticated) {
			return nil, Problem(ctx, problem.New(problem.Unauthenticated, ""))
		}
		qualifier := c.Permission().Qualifier
		if err != nil || (in.Collection != "" && qualifier != in.Collection) {
			continue
		}
		out.Body.Capabilities = append(out.Body.Capabilities, PaletteCommand{
			ID: c.ID(), Title: c.Title(), TitleKey: c.TitleKey(), Description: c.Description(), DescriptionKey: c.DescriptionKey(),
			Collection: qualifier, Required: requiredOf(c.InputSchema()),
			ReadOnly: c.Permission().ReadOnly(), Destructive: c.Destructive(),
		})
	}
	return out, nil
}

// requiredOf names the properties a JSON Schema requires.
func requiredOf(schema json.RawMessage) []string {
	var s struct {
		Required []string `json:"required"`
	}
	_ = json.Unmarshal(schema, &s) // the registry compiled it
	return append([]string{}, s.Required...)
}

// RunPalette runs a capability with the caller's permissions.
func (h *Handlers) RunPalette(ctx context.Context, in *RunPaletteInput) (*RunPaletteOutput, error) {
	registry, err := h.paletteRegistry(ctx)
	if err != nil {
		return nil, err
	}
	c, found := registry.Lookup(in.Body.Capability)
	if !found || !c.ExposedTo(capability.Palette) {
		return nil, Problem(ctx, problem.New(problem.NotFound, ""))
	}
	// Before anything else, so that what a caller may not do is refused whatever they send with it.
	err = h.mayRun(ctx, c)
	if agent(ctx) {
		err = capability.ErrForbidden // the palette is for people: a site agent has its own surfaces
	}
	if err != nil {
		return nil, h.paletteRefusal(ctx, c, in.Body.Input, err)
	}
	if c.Destructive() && !in.Body.Confirm {
		return nil, Problem(ctx, problem.New(problem.ValidationFailed, "This needs the person's confirmation.").With(
			problem.InvalidField{Pointer: "/confirm", Code: "confirmation_required", Detail: "send confirm: true once the person agreed"}))
	}
	input := in.Body.Input
	if len(input) == 0 || string(input) == "null" {
		input = json.RawMessage(`{}`)
	}
	result, err := registry.Invoke(ctx, capability.Palette, h.authz, c.ID(), input)
	switch {
	case errors.Is(err, capability.ErrForbidden):
		return nil, h.paletteRefusal(ctx, c, input, err)
	case errors.Is(err, capability.ErrInvalidInput):
		return nil, Problem(ctx, problem.New(problem.ValidationFailed, err.Error()))
	case err != nil:
		// Without the registry's "capability x:" in front, which the problems do not expect.
		return nil, Problem(ctx, errors.Unwrap(err))
	}
	out := &RunPaletteOutput{}
	out.Body.Capability, out.Body.Result = c.ID(), result
	return out, nil
}

// paletteRefusal answers a refused run as the API answers it: 401 for nobody, 404 for a read, 403 for the
// rest. A refused attempt to publish is written to the audit log, as the API does.
func (h *Handlers) paletteRefusal(ctx context.Context, c *capability.Capability, input json.RawMessage, err error) error {
	if errors.Is(err, ErrUnauthenticated) {
		return Problem(ctx, problem.New(problem.Unauthenticated, ""))
	}
	if c.Permission().Action == capability.Publish {
		var named struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(input, &named) // a body that is not an object has no entry to name
		if len(named.ID) <= 64 {
			h.content.Refused(ctx, c.Permission().Qualifier, named.ID, "entries.publication")
		}
	}
	if c.Permission().ReadOnly() {
		return Problem(ctx, problem.New(problem.NotFound, ""))
	}
	return Problem(ctx, problem.New(problem.Forbidden, ""))
}

// Package capability is the single capability registry of ADR 0014 (F-IA-06): every action exposed
// outside the code is declared here once, with its JSON Schemas, its permission and its surfaces. The MCP
// server, the ⌘K palette, agents, the API and WebMCP are generated from the registry, never written by
// hand for one surface.
//
// A declaration reads as one chain, whose errors are all returned by Registry.Register:
//
//	err := registry.Register(
//		capability.New[DraftInput, Draft]("articles.createDraft", "entries:articles.create").
//			Title("Create a draft").
//			Description("Create a draft entry in a collection.").
//			Input(draftInputSchema).
//			Output(draftSchema).
//			Expose(capability.MCP, capability.Palette, capability.Agents).
//			Handle(drafts.Create),
//	)
package capability

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
)

// Surface is a place where a capability is exposed.
type Surface string

// The surfaces of F-IA-06.
const (
	API     Surface = "api"
	MCP     Surface = "mcp"
	Palette Surface = "palette"
	Agents  Surface = "agents"
	WebMCP  Surface = "webmcp"
)

var surfaces = map[Surface]bool{API: true, MCP: true, Palette: true, Agents: true, WebMCP: true}

// idPattern is the ADR 0017 identifier format, `domain.name` in camelCase, which is also a valid MCP
// tool name.
var idPattern = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*\.[a-z][a-zA-Z0-9]*$`)

const maxIDLength = 64

// Handler runs a capability. Input arrives already validated against the input schema.
type Handler[In, Out any] func(ctx context.Context, in In) (Out, error)

// Capability is a registered capability. It is read-only.
type Capability struct {
	id          string
	title       string
	description string
	permission  Permission
	// others each grant the capability on their own, besides permission (OrAllowedBy).
	others      []Permission
	destructive bool
	input       *schema
	output      *schema
	surfaces    []Surface
	call        func(ctx context.Context, input []byte) (any, error)
}

// ID returns the stable identifier, e.g. `entries.createDraft`.
func (c *Capability) ID() string { return c.id }

// Title returns the English title.
func (c *Capability) Title() string { return c.title }

// Description returns the English description.
func (c *Capability) Description() string { return c.description }

// TitleKey returns the translation key of the title; the English title is its default value.
func (c *Capability) TitleKey() string { return "capabilities." + c.id + ".title" }

// DescriptionKey returns the translation key of the description.
func (c *Capability) DescriptionKey() string { return "capabilities." + c.id + ".description" }

// Permission returns the permission the caller must hold.
func (c *Capability) Permission() Permission { return c.permission }

// Permissions returns every permission that grants the capability: holding any one of them is enough.
// It has more than one only for a capability declared with OrAllowedBy.
func (c *Capability) Permissions() []Permission {
	return append([]Permission{c.permission}, c.others...)
}

// InputSchema returns the compact JSON Schema of the input.
func (c *Capability) InputSchema() json.RawMessage { return slices.Clone(c.input.source) }

// OutputSchema returns the compact JSON Schema of the output.
func (c *Capability) OutputSchema() json.RawMessage { return slices.Clone(c.output.source) }

// Destructive reports whether running the capability loses or hides something that a person would
// want back, so that a surface with a person in front of it asks them to confirm first.
func (c *Capability) Destructive() bool { return c.destructive }

// Surfaces returns the surfaces the capability is exposed to, sorted.
func (c *Capability) Surfaces() []Surface { return slices.Clone(c.surfaces) }

// ExposedTo reports whether the capability is exposed to the surface.
func (c *Capability) ExposedTo(s Surface) bool { return slices.Contains(c.surfaces, s) }

// Definition is a capability declaration ready to be registered; New returns one.
type Definition interface {
	build() (*Capability, error)
}

// Describe checks a declaration and returns what it declares, without registering it.
func Describe(d Definition) (*Capability, error) { return d.build() }

// Guard returns the declaration with every run of its handler passed to around, which calls run, or not,
// and returns its error or another. It is how a module's code is given a time limit (ADR 0100).
func Guard(d Definition, around func(ctx context.Context, run func(context.Context) error) error) Definition {
	return guarded{d, around}
}

type guarded struct {
	Definition
	around func(context.Context, func(context.Context) error) error
}

func (g guarded) build() (*Capability, error) {
	c, err := g.Definition.build()
	if err != nil {
		return nil, err
	}
	call := c.call
	c.call = func(ctx context.Context, input []byte) (any, error) {
		var out any
		err := g.around(ctx, func(ctx context.Context) (err error) {
			out, err = call(ctx, input)
			return err
		})
		if err != nil {
			return nil, err // and out is left alone: an abandoned run may still write to it
		}
		return out, nil
	}
	return c, nil
}

// Builder declares a capability whose handler takes In and returns Out.
type Builder[In, Out any] struct {
	id, permission, title, description string
	input, output                      string
	others                             []string
	destructive                        bool
	surfaces                           []Surface
	handler                            Handler[In, Out]
}

// New starts the declaration of a capability. The permission is mandatory (deny by default, ADR 0013).
func New[In, Out any](id, permission string) *Builder[In, Out] {
	return &Builder[In, Out]{id: id, permission: permission}
}

// OrAllowedBy lets each of these permissions grant the capability too. It is only for a capability that
// answers about several collections, such as listing them: the handler must then return what the caller
// holds and nothing else. Every permission carries the same action as the first.
func (b *Builder[In, Out]) OrAllowedBy(permissions ...string) *Builder[In, Out] {
	b.others = append(b.others, permissions...)
	return b
}

// Destructive marks a capability that a person must confirm before it runs, from the palette or any
// other surface with a person in front of it.
func (b *Builder[In, Out]) Destructive() *Builder[In, Out] { b.destructive = true; return b }

// Title sets the English title, shown in the palette and as the MCP tool title.
func (b *Builder[In, Out]) Title(title string) *Builder[In, Out] { b.title = title; return b }

// Description sets the English description, which tells agents when to use the capability.
func (b *Builder[In, Out]) Description(d string) *Builder[In, Out] { b.description = d; return b }

// Input sets the JSON Schema of the input.
func (b *Builder[In, Out]) Input(schema string) *Builder[In, Out] { b.input = schema; return b }

// Output sets the JSON Schema of the output.
func (b *Builder[In, Out]) Output(schema string) *Builder[In, Out] { b.output = schema; return b }

// Expose adds surfaces the capability is exposed to.
func (b *Builder[In, Out]) Expose(s ...Surface) *Builder[In, Out] {
	b.surfaces = append(b.surfaces, s...)
	return b
}

// Handle sets the handler.
func (b *Builder[In, Out]) Handle(h Handler[In, Out]) *Builder[In, Out] { b.handler = h; return b }

func (b *Builder[In, Out]) build() (*Capability, error) {
	c, err := b.check()
	if err != nil {
		return nil, fmt.Errorf("capability %q: %w: %w", b.id, ErrInvalid, err)
	}
	handler := b.handler
	c.call = func(ctx context.Context, input []byte) (any, error) {
		var in In
		if err := json.Unmarshal(input, &in); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidInput, err)
		}
		return handler(ctx, in)
	}
	return c, nil
}

// check validates the declaration; each rule is a small function so that the list reads as the spec.
func (b *Builder[In, Out]) check() (*Capability, error) {
	c := &Capability{id: b.id, title: b.title, description: b.description, destructive: b.destructive}
	var err error
	if err = b.checkText(); err != nil {
		return nil, err
	}
	if c.permission, err = ParsePermission(b.permission); err != nil {
		return nil, err
	}
	if c.surfaces, err = b.checkSurfaces(c.permission); err != nil {
		return nil, err
	}
	if c.others, err = b.checkOthers(c.permission); err != nil {
		return nil, err
	}
	if c.input, err = compileSchema("mem://capabilities/"+b.id+"/input.json", b.input); err != nil {
		return nil, fmt.Errorf("input schema: %w", err)
	}
	if c.output, err = compileSchema("mem://capabilities/"+b.id+"/output.json", b.output); err != nil {
		return nil, fmt.Errorf("output schema: %w", err)
	}
	return c, nil
}

func (b *Builder[In, Out]) checkText() error {
	switch {
	case len(b.id) > maxIDLength || !idPattern.MatchString(b.id):
		return fmt.Errorf("the id must be domain.name in camelCase, at most %d characters", maxIDLength)
	case b.title == "":
		return fmt.Errorf("missing title")
	case b.description == "":
		return fmt.Errorf("missing description")
	case b.handler == nil:
		return fmt.Errorf("missing handler")
	}
	return nil
}

// checkOthers parses the alternative permissions; the same action as the first keeps the read-only hint
// and the rule on what tokens never hold true for all of them.
func (b *Builder[In, Out]) checkOthers(first Permission) ([]Permission, error) {
	out := make([]Permission, 0, len(b.others))
	for _, raw := range b.others {
		p, err := ParsePermission(raw)
		if err != nil {
			return nil, err
		}
		if p.Action != first.Action || p.Resource != first.Resource {
			return nil, fmt.Errorf("permission %s must be the same resource and action as %s", p, first)
		}
		out = append(out, p)
	}
	return out, nil
}

func (b *Builder[In, Out]) checkSurfaces(p Permission) ([]Surface, error) {
	if len(b.surfaces) == 0 {
		return nil, fmt.Errorf("exposed to no surface")
	}
	out := slices.Clone(b.surfaces)
	slices.Sort(out)
	out = slices.Compact(out)
	for _, s := range out {
		if !surfaces[s] {
			return nil, fmt.Errorf("unknown surface %q", s)
		}
		if (s == MCP || s == Agents) && p.ForbiddenToTokens() {
			return nil, fmt.Errorf("permission %s can never be held by %s tokens (ADR 0013)", p, s)
		}
	}
	return out, nil
}

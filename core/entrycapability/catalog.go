// Package entrycapability declares the content capabilities in the registry (ADR 0014, F-IA-06): listing
// collections, listing and reading entries, creating and updating drafts, plus those of the publication
// workflow (core/publishing), and reading the media library. It knows no surface: the MCP
// server, agents and whatever comes next are generated from what it registers.
//
// Permissions are per collection, so the capabilities are generated per collection and follow the
// collections of the site. The registry checks the permission of each call; the handlers apply what it
// cannot see: field rules, the draft rule and the guard of block styles. They read the caller with
// auth.PrincipalFrom and refuse a call without one.
package entrycapability

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/publishing"
	"github.com/rubrel/rubrel/core/render/markdown"
	"github.com/rubrel/rubrel/core/styles"
)

// Content is what the capabilities need of content.Service.
type Content interface {
	Collections(ctx context.Context) ([]content.Collection, error)
	Collection(ctx context.Context, handle string) (content.Collection, error)
	CurrentSchema(ctx context.Context, collection string) (content.SchemaRevision, error)
	Entries(ctx context.Context, collection string, p content.QueryParams) (content.Page, error)
	Entry(ctx context.Context, collection, id string) (content.Entry, error)
	CreateEntry(ctx context.Context, e content.Entry) (content.Entry, error)
	UpdateEntryIf(ctx context.Context, e content.Entry, expect content.Expect) (content.Entry, error)
	Locales(ctx context.Context) (content.Locales, error)
	CreateTranslation(ctx context.Context, collection, id, locale, slug string) (content.Entry, error)
	UsedIn(ctx context.Context, collection, id string) (content.Usage, error)
}

// Catalog builds the registry of the site's content capabilities. It is safe for concurrent use.
type Catalog struct {
	Content Content
	// Markdown writes the Markdown form of an entry's block documents.
	Markdown markdown.Writer
	// Styles is the theme's style configuration (ADR 0042), nil without a theme that has one.
	Styles *styles.Config
	// Media is the media library, nil on a server without one.
	Media Media
	// Workflow, when set, declares the publication capabilities of every collection (ADR 0044). The
	// registry keeps what takes content online or offline away from MCP and agents (ADR 0016).
	Workflow *content.Service
	// Modules, when set, gives the actions of the modules that run, and a key that changes with them
	// (ADR 0100). One that takes the name of an action of the core is left out.
	Modules func() (key string, actions []capability.Definition)

	mu       sync.Mutex
	key      string
	registry *capability.Registry
}

// Registry returns the capabilities of the collections that exist now. It is rebuilt only when a
// collection appears, disappears, is renamed or is sorted another way: everything else is read at call time.
func (c *Catalog) Registry(ctx context.Context) (*capability.Registry, error) {
	collections, err := c.Content.Collections(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the collections: %w", err)
	}
	languages, err := c.Content.Locales(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the languages: %w", err)
	}
	var key strings.Builder
	fmt.Fprintf(&key, "%t", languages.Multiple())
	for _, col := range collections {
		fmt.Fprintf(&key, "%q%q%q%t", col.Handle, col.Name, col.Sort, col.Classification)
	}
	var actions []capability.Definition
	if c.Modules != nil {
		var ofModules string
		ofModules, actions = c.Modules()
		key.WriteString(ofModules)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.registry == nil || c.key != key.String() {
		registry, err := c.build(ctx, collections, languages)
		if err != nil {
			return nil, err
		}
		for _, action := range actions {
			if err := registry.Register(action); err != nil {
				slog.WarnContext(ctx, "the action of a module is left out", "error", err)
			}
		}
		c.registry, c.key = registry, key.String()
	}
	return c.registry, nil
}

func (c *Catalog) build(ctx context.Context, collections []content.Collection, languages content.Locales) (*capability.Registry, error) {
	registry := capability.NewRegistry()
	if err := c.registerMedia(registry); err != nil {
		return nil, err
	}
	var listed []content.Collection
	for _, col := range collections {
		if err := c.register(registry, col, languages); err != nil {
			// A handle no permission can name, or one that collides once written in camelCase, must not
			// take the other collections down.
			slog.WarnContext(ctx, "collection left out of the capabilities", "collection", col.Handle, "error", err)
			continue
		}
		listed = append(listed, col)
		if err := c.registerWorkflow(registry, col.Handle); err != nil {
			slog.WarnContext(ctx, "publication capabilities left out", "collection", col.Handle, "error", err)
		}
	}
	if len(listed) == 0 {
		return registry, nil
	}
	return registry, registry.Register(c.listCollections(listed))
}

func (c *Catalog) registerWorkflow(registry *capability.Registry, collection string) error {
	if c.Workflow == nil {
		return nil
	}
	var guard content.WriteGuard
	if c.Styles != nil {
		// The publication capabilities are the people's (palette), never a token's: the caller may
		// write custom styles if they hold styles.manage, as in the API.
		guard = func(ctx context.Context, stored, next json.RawMessage) error {
			p, signedIn := auth.PrincipalFrom(ctx)
			return c.checkStyles(stored, next, signedIn && p.Allows(manageStyles))
		}
	}
	return publishing.Register(registry, c.Workflow, collection, guard)
}

// register declares the capabilities of one collection, and translating on a multilingual site, all or none: a definition that cannot be
// registered fails the first call, before anything of the collection is in the registry.
func (c *Catalog) register(registry *capability.Registry, col content.Collection, languages content.Locales) error {
	definitions := []capability.Definition{
		define(col, listTool, c.lister(col)), define(col, getTool, c.get),
		define(col, createTool, c.create), define(col, updateTool, c.update),
	}
	if col.Classification {
		definitions = append(definitions, define(col, usagesTool, c.usages))
	}
	if languages.Multiple() {
		definitions = append(definitions, define(col, translateTool, c.translate))
	}
	for _, d := range definitions {
		if err := registry.Register(d); err != nil {
			return err
		}
	}
	return nil
}

// Prefix writes a collection handle as the domain of a capability identifier: camelCase, since an
// identifier takes no hyphen (ADR 0017).
func Prefix(handle string) string {
	parts := strings.Split(handle, "-")
	for i := 1; i < len(parts); i++ {
		if parts[i] != "" {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	return strings.Join(parts, "")
}

// invalid is an input the schema of a capability cannot refuse.
func invalid(pointer, detail string) error {
	return &InputError{Pointer: pointer, Detail: detail}
}

// InputError is an argument refused by a handler, with its JSON Pointer in the arguments.
type InputError struct{ Pointer, Detail string }

func (e *InputError) Error() string { return e.Pointer + ": " + e.Detail }

// Is makes errors.Is(err, capability.ErrInvalidInput) true.
func (e *InputError) Is(target error) bool { return errors.Is(target, capability.ErrInvalidInput) }

var manageStyles = capability.Permission{Resource: "styles", Action: capability.Manage}

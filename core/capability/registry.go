package capability

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Errors returned by the registry; test them with errors.Is.
var (
	ErrInvalid       = errors.New("invalid capability")
	ErrDuplicate     = errors.New("duplicate capability")
	ErrNotFound      = errors.New("capability not found")
	ErrNotExposed    = errors.New("capability not exposed to this surface")
	ErrForbidden     = errors.New("permission denied")
	ErrInvalidInput  = errors.New("invalid input")
	ErrInvalidOutput = errors.New("invalid output")
)

// Authorizer decides whether the actor in ctx holds a permission. The registry denies by default: a
// nil Authorizer refuses every call.
type Authorizer interface {
	Authorize(ctx context.Context, p Permission) error
}

// Registry holds the capabilities. It is safe for concurrent use; the zero value is not, use NewRegistry.
type Registry struct {
	mu   sync.RWMutex
	byID map[string]*Capability
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{byID: map[string]*Capability{}}
}

// Register validates a declaration and adds it. It fails on an invalid declaration (ErrInvalid) or an
// identifier already registered (ErrDuplicate).
func (r *Registry) Register(d Definition) error {
	c, err := d.build()
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, taken := r.byID[c.id]; taken {
		return fmt.Errorf("capability %q: %w", c.id, ErrDuplicate)
	}
	r.byID[c.id] = c
	return nil
}

// Lookup returns the capability with the given identifier.
func (r *Registry) Lookup(id string) (*Capability, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.byID[id]
	return c, ok
}

// All returns every capability, sorted by identifier.
func (r *Registry) All() []*Capability {
	r.mu.RLock()
	all := make([]*Capability, 0, len(r.byID))
	for _, c := range r.byID {
		all = append(all, c)
	}
	r.mu.RUnlock()
	slices.SortFunc(all, func(a, b *Capability) int { return strings.Compare(a.id, b.id) })
	return all
}

// ExposedTo returns the capabilities exposed to a surface, sorted by identifier.
func (r *Registry) ExposedTo(s Surface) []*Capability {
	return slices.DeleteFunc(r.All(), func(c *Capability) bool { return !c.ExposedTo(s) })
}

// Invoke runs a capability on behalf of a surface, with JSON in and out, as the generated surfaces do.
// In order: the capability must be exposed to the surface, the actor must hold its permission, the input
// must match the input schema, and the handler's result must match the output schema.
func (r *Registry) Invoke(ctx context.Context, via Surface, authz Authorizer, id string, input json.RawMessage) (json.RawMessage, error) {
	c, ok := r.Lookup(id)
	if !ok {
		return nil, fmt.Errorf("capability %q: %w", id, ErrNotFound)
	}
	if !c.ExposedTo(via) {
		return nil, fmt.Errorf("capability %q via %s: %w", id, via, ErrNotExposed)
	}
	if authz == nil {
		return nil, fmt.Errorf("capability %q: %w: no authorizer", id, ErrForbidden)
	}
	if err := authorizeAny(ctx, authz, c.Permissions()); err != nil {
		return nil, fmt.Errorf("capability %q: %w: %w", id, ErrForbidden, err)
	}
	if err := c.input.validate(input); err != nil {
		return nil, fmt.Errorf("capability %q: %w: %w", id, ErrInvalidInput, err)
	}
	out, err := c.call(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("capability %q: %w", id, err)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("capability %q: %w: %w", id, ErrInvalidOutput, err)
	}
	if err := c.output.validate(raw); err != nil {
		return nil, fmt.Errorf("capability %q: %w: %w", id, ErrInvalidOutput, err)
	}
	return raw, nil
}

// authorizeAny succeeds when the authorizer grants one of the permissions; otherwise it returns the
// refusal of the first.
func authorizeAny(ctx context.Context, authz Authorizer, permissions []Permission) error {
	var refusal error
	for _, p := range permissions {
		err := authz.Authorize(ctx, p)
		if err == nil {
			return nil
		}
		if refusal == nil {
			refusal = err
		}
	}
	return refusal
}

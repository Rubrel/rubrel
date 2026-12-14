package entrycapability

// What the registry's permission check cannot see (ADR 0013): the field rules of the caller, applied to
// what leaves and to what comes in.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/validation"
)

// rules are the restricted fields of one collection for the caller of a request.
type rules map[string]permission.FieldAccess

func caller(ctx context.Context) (*auth.Principal, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return nil, fmt.Errorf("%w: no caller", capability.ErrForbidden)
	}
	return p, nil
}

// holds reports whether the caller may take an action on a collection's entries. Entries record no
// author yet, so an own scope cannot be checked on an existing one: it only allows creating (ADR 0045).
// The check is here, not only in a surface, so that every surface gets it.
func holds(p *auth.Principal, collection string, action capability.Action) bool {
	scope, ok := p.Scope(entries(collection, action))
	return ok && (scope == permission.All || action == capability.Create)
}

// rulesFor returns the field rules of a caller who may take every one of the actions.
func rulesFor(ctx context.Context, collection string, actions ...capability.Action) (rules, error) {
	p, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	for _, action := range actions {
		if !holds(p, collection, action) {
			return nil, fmt.Errorf("%w: %s on %s", capability.ErrForbidden, action, collection)
		}
	}
	return p.RestrictedFields(collection), nil
}

func (r rules) hidden(field string) bool {
	access, ok := r[field]
	return ok && !access.CanRead()
}

func (r rules) hidesAny() bool {
	for field := range r {
		if r.hidden(field) {
			return true
		}
	}
	return false
}

// fields decodes entry data into its top-level fields, each kept as written.
func fields(data json.RawMessage) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("decode the entry data: %w", err)
	}
	return out, nil
}

// visible returns the data without the fields hidden from the caller.
func (r rules) visible(data json.RawMessage) (json.RawMessage, error) {
	if !r.hidesAny() {
		return data, nil
	}
	all, err := fields(data)
	if err != nil {
		return nil, err
	}
	maps.DeleteFunc(all, func(field string, _ json.RawMessage) bool { return r.hidden(field) })
	return json.Marshal(all)
}

// writable refuses data that names a field the caller may not write. Refusing is better than dropping:
// the client learns that its value was not stored.
func (r rules) writable(data map[string]json.RawMessage) error {
	var denied []string
	for field := range data {
		if _, restricted := r[field]; restricted {
			denied = append(denied, field)
		}
	}
	if len(denied) == 0 {
		return nil
	}
	slices.Sort(denied)
	refusal := problem.New(problem.Forbidden, "You may not write these fields.")
	for _, field := range denied {
		refusal = refusal.With(problem.InvalidField{Pointer: "/data/" + field, Code: "forbidden", Detail: "this field is not writable"})
	}
	return refusal
}

// redact removes from a validation failure whatever could describe a hidden field: its own errors, and
// the messages about the whole document, which may quote it.
func (r rules) redact(err error) error {
	var invalid *validation.Error
	if !r.hidesAny() || !errors.As(err, &invalid) {
		return err
	}
	out := &validation.Error{}
	concealed := false
	for _, f := range invalid.Fields {
		field, _, _ := strings.Cut(strings.TrimPrefix(f.Path, "/"), "/")
		if field == "" || r.hidden(field) {
			concealed = true
			continue
		}
		out.Fields = append(out.Fields, f)
	}
	if concealed {
		out.Fields = append(out.Fields, validation.FieldError{Code: "schema", Message: "the entry does not match the collection's schema"})
	}
	return fmt.Errorf("%w: %w", content.ErrInvalid, out)
}

// schema returns the collection's JSON Schema as the caller may see it. With hidden fields it is rebuilt
// from the visible properties alone: any other keyword could name a hidden one.
func (r rules) schema(source json.RawMessage) (json.RawMessage, error) {
	if !r.hidesAny() {
		return source, nil
	}
	var full struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
		Defs       json.RawMessage            `json:"$defs,omitempty"`
	}
	if err := json.Unmarshal(source, &full); err != nil {
		return nil, fmt.Errorf("decode the collection schema: %w", err)
	}
	maps.DeleteFunc(full.Properties, func(field string, _ json.RawMessage) bool { return r.hidden(field) })
	out := map[string]any{"type": "object", "properties": full.Properties}
	if required := slices.DeleteFunc(full.Required, r.hidden); len(required) > 0 {
		out["required"] = required
	}
	if full.Defs != nil {
		out["$defs"] = full.Defs
	}
	return json.Marshal(out)
}

func (r rules) readOnly() []string {
	var out []string
	for field, access := range r {
		if access.CanRead() {
			out = append(out, field)
		}
	}
	slices.Sort(out)
	return out
}

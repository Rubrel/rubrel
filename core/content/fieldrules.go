package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/validation"
)

// The field rules of ADR 0013 (F-USR-01), applied by the service so that every surface gets them: a
// hidden field leaves no response, filter or sort, and neither a hidden nor a read-only field can be
// written. A write keeps the stored value of the fields the caller may not write.

// ForbiddenFieldsError reports the fields of a write the caller may not write.
type ForbiddenFieldsError struct {
	Fields []string
}

func (e *ForbiddenFieldsError) Error() string {
	return "you may not write " + strings.Join(e.Fields, ", ")
}

// Is makes errors.Is(err, ErrForbidden) true.
func (e *ForbiddenFieldsError) Is(target error) bool { return target == ErrForbidden }

// fieldRules are the restricted top-level fields of a collection for the caller of a request.
type fieldRules map[string]permission.FieldAccess

func rulesOf(ctx context.Context, collection string) fieldRules {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return nil
	}
	return p.RestrictedFields(collection)
}

// HiddenFields lists the fields of a collection the caller of ctx may not read.
func HiddenFields(ctx context.Context, collection string) []string {
	var hidden []string
	for field, access := range rulesOf(ctx, collection) {
		if !access.CanRead() {
			hidden = append(hidden, field)
		}
	}
	slices.Sort(hidden)
	return hidden
}

// VisibleSchema returns a collection's JSON Schema without the fields hidden from the caller. With
// hidden fields it is rebuilt from the visible properties alone: any other keyword could name one.
func VisibleSchema(ctx context.Context, collection string, schema json.RawMessage) json.RawMessage {
	hidden := HiddenFields(ctx, collection)
	if len(hidden) == 0 {
		return schema
	}
	var full struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
		Defs       json.RawMessage            `json:"$defs,omitempty"`
	}
	_ = json.Unmarshal(schema, &full) // a schema that is not an object shows no property
	isHidden := func(field string) bool { return slices.Contains(hidden, field) }
	maps.DeleteFunc(full.Properties, func(field string, _ json.RawMessage) bool { return isHidden(field) })
	out := map[string]any{"type": "object", "properties": full.Properties}
	if required := slices.DeleteFunc(full.Required, isHidden); len(required) > 0 {
		out["required"] = required
	}
	if full.Defs != nil {
		out["$defs"] = full.Defs
	}
	visible, _ := json.Marshal(out) // decoded values always encode
	return visible
}

// ReadOnlyFields lists the fields of a collection the caller of ctx may read but not write.
func ReadOnlyFields(ctx context.Context, collection string) []string {
	var readOnly []string
	for field, access := range rulesOf(ctx, collection) {
		if access.CanRead() {
			readOnly = append(readOnly, field)
		}
	}
	slices.Sort(readOnly)
	return readOnly
}

// WithoutFields removes top-level fields from entry data. Data that is not an object cannot be
// filtered, so nothing of it is kept.
func WithoutFields(data json.RawMessage, names []string) json.RawMessage {
	if len(names) == 0 {
		return data
	}
	all := object(data)
	if all == nil {
		return json.RawMessage(`{}`)
	}
	for _, name := range names {
		delete(all, name)
	}
	out, _ := json.Marshal(all) // decoded values always encode
	return out
}

func (r fieldRules) hidden() []string {
	var names []string
	for field, access := range r {
		if !access.CanRead() {
			names = append(names, field)
		}
	}
	return names
}

func (r fieldRules) entry(e Entry) Entry {
	e.Data = WithoutFields(e.Data, r.hidden())
	return e
}

func (r fieldRules) revision(v Revision) Revision {
	v.Data = WithoutFields(v.Data, r.hidden())
	return v
}

// unrestricted removes every field the caller may not write.
func (r fieldRules) unrestricted(data json.RawMessage) json.RawMessage {
	return WithoutFields(data, slices.Collect(maps.Keys(r)))
}

// merge returns what a write stores: next, with the stored values of the fields the caller may not
// write. Naming a hidden field is refused whatever the value, so that no answer confirms a guess; a
// read-only one may be sent back unchanged, as a client that replaces the whole document does.
func (r fieldRules) merge(stored, next json.RawMessage) (json.RawMessage, error) {
	if len(r) == 0 {
		return next, nil
	}
	in := object(next)
	if in == nil {
		return nil, fmt.Errorf("%w: data must be a JSON object", ErrInvalid)
	}
	old := object(stored)
	var denied []string
	for field, access := range r {
		given, named := in[field]
		kept, had := old[field]
		if named && (!access.CanRead() || !had || !sameJSON(given, kept)) {
			denied = append(denied, field)
		}
		if had {
			in[field] = kept
		}
	}
	if len(denied) > 0 {
		slices.Sort(denied)
		return nil, &ForbiddenFieldsError{Fields: denied}
	}
	return json.Marshal(in)
}

// conceal removes from a validation failure whatever could describe a hidden field: its own errors,
// and the messages about the whole document, which may quote it.
func (r fieldRules) conceal(err error) error {
	var invalid *validation.Error
	hidden := r.hidden()
	if len(hidden) == 0 || !errors.As(err, &invalid) {
		return err
	}
	out := &validation.Error{}
	concealed := false
	for _, f := range invalid.Fields {
		field, _, _ := strings.Cut(strings.TrimPrefix(f.Path, "/"), "/")
		if field == "" || slices.Contains(hidden, field) {
			concealed = true
			continue
		}
		out.Fields = append(out.Fields, f)
	}
	if concealed {
		out.Fields = append(out.Fields, validation.FieldError{Code: "schema", Message: "the entry does not match the collection's schema"})
	}
	return fmt.Errorf("%w: %w", ErrInvalid, out)
}

// without returns the fields a query may name: hidden ones are unknown to the caller, so that the
// answer does not reveal they exist (ADR 0011).
func (f schemaFields) without(names []string) schemaFields {
	if len(names) == 0 {
		return f
	}
	f.root.Properties = maps.Clone(f.root.Properties)
	for _, name := range names {
		delete(f.root.Properties, name)
	}
	return f
}

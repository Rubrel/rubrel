// Package model is the content model as an administrator edits it (F-CONT-02 to F-CONT-05,
// ADR 0050): blueprints made of fields. It is not a second schema: Compile turns it into the JSON
// Schema that validates entries (ADR 0004) and records it inside that schema, under x-rubrel-model,
// so both live in one versioned document. Read gets it back, or derives it from a hand-written schema.
//
// A field type is the six points of ADR 0019: its schema (schema.go), storage (the entry's JSONB),
// validation (that schema), admin and API rendering (this package's Field) and help.
package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
)

// ErrInvalid reports a model that cannot be compiled.
var ErrInvalid = errors.New("invalid content model")

// Type is the type of a field (F-CONT-04).
type Type string

// The core field types. Custom keeps a property of a hand-written schema that no type describes; Set
// stands for the fields of a reusable field set (F-CONT-03).
const (
	Text        Type = "text"
	Textarea    Type = "textarea"
	RichText    Type = "richtext"
	Number      Type = "number"
	Boolean     Type = "boolean"
	Date        Type = "date"
	DateTime    Type = "datetime"
	Select      Type = "select"
	Reference   Type = "reference"
	Media       Type = "media"
	Link        Type = "link"
	Color       Type = "color"
	Geolocation Type = "geolocation"
	Group       Type = "group"
	Repeater    Type = "repeater"
	Blocks      Type = "blocks"
	JSON        Type = "json"
	Custom      Type = "custom"
	Set         Type = "set"
)

// AcceptImage is the Accept of a media field that holds images only.
const AcceptImage = "image"

// BlueprintKey is the reserved property of an entry's data that names its blueprint; an entry without
// it follows the first one.
const BlueprintKey = "_blueprint"

// Model is the source of a collection's schema.
type Model struct {
	// Blueprints are the shapes an entry may take; the first one is the default.
	Blueprints []Blueprint `json:"blueprints"`
	// Extra keeps the top-level keywords of a hand-written schema that the model does not describe.
	Extra map[string]json.RawMessage `json:"extra,omitempty"`
}

// Blueprint is one shape of entry (F-CONT-02).
type Blueprint struct {
	Key    string  `json:"key"`
	Label  string  `json:"label,omitempty"`
	Fields []Field `json:"fields"`
}

// Field describes one field and its settings (F-CONT-05).
type Field struct {
	Key      string          `json:"key,omitempty"`
	Type     Type            `json:"type"`
	Label    string          `json:"label,omitempty"`
	Help     string          `json:"help,omitempty"`
	Required bool            `json:"required,omitempty"`
	Default  json.RawMessage `json:"default,omitempty"`
	// Indexed marks a field meant for sorting and filtering.
	Indexed bool `json:"indexed,omitempty"`
	// Shared marks a top-level field that every translation of an entry holds alike (ADR 0091).
	Shared bool `json:"shared,omitempty"`
	// When shows the field, and requires it, only while a sibling holds a value.
	When *Condition `json:"when,omitempty"`

	MinLength *int     `json:"min_length,omitempty"`
	MaxLength *int     `json:"max_length,omitempty"`
	Pattern   string   `json:"pattern,omitempty"`
	Min       *float64 `json:"min,omitempty"`
	Max       *float64 `json:"max,omitempty"`
	Integer   bool     `json:"integer,omitempty"`
	MinItems  *int     `json:"min_items,omitempty"`
	MaxItems  *int     `json:"max_items,omitempty"`
	// Options are the choices of a select field.
	Options []Option `json:"options,omitempty"`
	// Multiple lets a select, a reference or a media field hold several values.
	Multiple bool `json:"multiple,omitempty"`
	// To names the collections a reference may point to; several make it polymorphic (F-CONT-08).
	To []string `json:"to,omitempty"`
	// Accept limits a media field to "image"; "" takes any file of the media library.
	Accept string `json:"accept,omitempty"`
	// Fields are those of a group or of each item of a repeater.
	Fields []Field `json:"fields,omitempty"`
	// Set names the field set whose fields take this place.
	Set string `json:"set,omitempty"`
	// Schema is the property of a custom field, kept as written.
	Schema json.RawMessage `json:"schema,omitempty"`
}

// Condition is met while the sibling field Field equals Equals.
type Condition struct {
	Field  string          `json:"field"`
	Equals json.RawMessage `json:"equals"`
}

// Option is one choice of a select field.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label,omitempty"`
}

// Sets gives the fields of the field sets a model includes, by handle.
type Sets map[string][]Field

var (
	keyPattern       = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)
	blueprintPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

// reserved are the names of the columns every entry has: a data field of that name could not be
// filtered or sorted on.
var reserved = []string{"id", "slug", "locale", "status", "created_at", "updated_at"}

// maxDepth bounds groups within groups.
const maxDepth = 5

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

// Expand returns the model with every field set replaced by its fields.
func (m Model) Expand(sets Sets) (Model, error) {
	out := Model{Extra: m.Extra}
	for _, b := range m.Blueprints {
		fields, err := expand(b.Fields, sets, 0)
		if err != nil {
			return Model{}, err
		}
		b.Fields = fields
		out.Blueprints = append(out.Blueprints, b)
	}
	return out, nil
}

func expand(fields []Field, sets Sets, depth int) ([]Field, error) {
	if depth > maxDepth {
		return nil, invalid("fields are nested too deeply")
	}
	out := make([]Field, 0, len(fields))
	for _, f := range fields {
		switch {
		case f.Type == Set:
			included, ok := sets[f.Set]
			if !ok {
				return nil, invalid("there is no field set %q", f.Set)
			}
			// A set includes no set: one level is enough and cannot loop.
			if slices.ContainsFunc(included, func(f Field) bool { return f.Type == Set }) {
				return nil, invalid("field set %q includes another set", f.Set)
			}
			out = append(out, included...)
		case len(f.Fields) > 0:
			nested, err := expand(f.Fields, sets, depth+1)
			if err != nil {
				return nil, err
			}
			f.Fields = nested
			out = append(out, f)
		default:
			out = append(out, f)
		}
	}
	return out, nil
}

// SetsUsed lists the field sets the model includes, sorted.
func (m Model) SetsUsed() []string {
	var used []string
	var walk func([]Field)
	walk = func(fields []Field) {
		for _, f := range fields {
			if f.Type == Set {
				used = append(used, f.Set)
			}
			walk(f.Fields)
		}
	}
	for _, b := range m.Blueprints {
		walk(b.Fields)
	}
	slices.Sort(used)
	return slices.Compact(used)
}

// Blueprint returns the blueprint with this key, the default one for "".
func (m Model) Blueprint(key string) Blueprint {
	for _, b := range m.Blueprints {
		if b.Key == key {
			return b
		}
	}
	if len(m.Blueprints) == 0 {
		return Blueprint{}
	}
	return m.Blueprints[0]
}

// Without returns the model minus the top-level fields named: those a caller may not see. Conditions
// that would name one go too.
func (m Model) Without(names []string) Model {
	if len(names) == 0 {
		return m
	}
	hidden := func(name string) bool { return slices.Contains(names, name) }
	out := Model{}
	for _, b := range m.Blueprints {
		fields := make([]Field, 0, len(b.Fields))
		for _, f := range b.Fields {
			if hidden(f.Key) {
				continue
			}
			if f.When != nil && hidden(f.When.Field) {
				f.When = nil
			}
			fields = append(fields, f)
		}
		b.Fields = fields
		out.Blueprints = append(out.Blueprints, b)
	}
	return out
}

// Find returns the field at a path of keys through groups and repeaters, from the first blueprint
// that has it.
func (m Model) Find(path []string) (Field, bool) {
	for _, b := range m.Blueprints {
		if f, ok := find(b.Fields, path); ok {
			return f, true
		}
	}
	return Field{}, false
}

func find(fields []Field, path []string) (Field, bool) {
	for _, f := range fields {
		switch {
		case len(path) == 0 || f.Key != path[0]:
		case len(path) == 1:
			return f, true
		default:
			return find(f.Fields, path[1:])
		}
	}
	return Field{}, false
}

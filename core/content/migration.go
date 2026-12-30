package content

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/rubrel/rubrel/core/validation"
)

// Spec: F-CONT-09, ADR-0050: a schema change is refused when a stored entry would lose data, unless an
// explicit migration says what becomes of it.

// ErrDataLoss reports a schema change refused because stored data would be lost; errors.As to
// *DataLossError for the details.
var ErrDataLoss = errors.New("the change would lose data")

// DataLossError carries what a refused change would have broken.
type DataLossError struct{ Impact Impact }

func (e *DataLossError) Error() string {
	return fmt.Sprintf("%s in %d entries", ErrDataLoss, e.Impact.Refused)
}

// Is makes errors.Is(err, ErrDataLoss) true.
func (e *DataLossError) Is(target error) bool { return target == ErrDataLoss }

// The operations of a content migration.
const (
	// RenameField moves a field's data under another key.
	RenameField = "rename"
	// DropField deletes a field's data.
	DropField = "drop"
	// FillField gives the field's default to the entries that have no value.
	FillField = "fill"
)

// Migration is one explicit operation on stored data. Field is a key, or a dotted path into groups and
// repeaters; To is the new key of a rename.
type Migration struct {
	Op    string `json:"op" enum:"rename,drop,fill"`
	Field string `json:"field"`
	To    string `json:"to,omitempty"`
}

// Impact is what a schema change does to the stored entries of the collections it touches.
type Impact struct {
	// Entries counts the stored copies the migration rewrites.
	Entries int `json:"rewritten"`
	// Incomplete counts those missing a value the new schema requires: nothing is lost, and their
	// editors are asked for it at the next save.
	Incomplete int `json:"incomplete"`
	// Refused counts the problems that stop the change; Problems lists the first ones.
	Refused  int       `json:"refused"`
	Problems []Refusal `json:"problems,omitempty"`
}

// Refusal is one stored value the change would lose.
type Refusal struct {
	Collection string `json:"collection"`
	EntryID    string `json:"entry_id"`
	Slug       string `json:"slug"`
	// Copy is the stored copy concerned: working, published or scheduled.
	Copy  string `json:"copy"`
	Field string `json:"field"`
	// Reason is "removed", "scheduled", "exists" or the JSON Schema keyword the value breaks.
	Reason string `json:"reason"`
}

const maxRefusals = 20

func (i *Impact) refuse(r Refusal) {
	i.Refused++
	if len(i.Problems) < maxRefusals {
		i.Problems = append(i.Problems, r)
	}
}

func checkMigrations(ops []Migration) error {
	for _, op := range ops {
		known := op.Op == DropField || op.Op == FillField || (op.Op == RenameField && op.To != "" && !strings.Contains(op.To, "."))
		if !known || op.Field == "" {
			return fmt.Errorf("%w: a migration is drop, fill or rename (with a new key) of a field", ErrInvalid)
		}
	}
	return nil
}

// reviewer judges the stored copies of one collection against its next schema.
type reviewer struct {
	collection    string
	before, after compiledSchema
	ops           []Migration
	impact        *Impact
}

// review returns the data a copy must become, or nil when it stays as it is.
func (r reviewer) review(c StoredCopy) json.RawMessage {
	data, ok := decodeObject(c.Data)
	if !ok {
		return nil
	}
	refuse := func(field, reason string) {
		r.impact.refuse(Refusal{Collection: r.collection, EntryID: c.EntryID, Slug: c.Slug, Copy: c.Copy, Field: field, Reason: reason})
	}
	for _, op := range r.ops {
		r.apply(data, op, refuse)
	}
	// A removed field without a value goes quietly; one with a value is what F-CONT-09 protects,
	// and a closed schema refuses it below. In the trash, it goes either way.
	for name, value := range data {
		if (value == nil || c.Trashed) && r.before.fields.hasTopLevel(name) && !r.after.fields.hasTopLevel(name) {
			delete(data, name)
		}
	}
	encoded, _ := json.Marshal(data) // decoded values always encode
	if !c.Trashed {
		r.validate(c.Data, encoded, refuse)
	}
	if original, _ := decodeObject(c.Data); reflect.DeepEqual(original, data) {
		return nil
	}
	if c.Copy == ScheduledCopy {
		refuse("", "scheduled") // the planned revision cannot be rewritten: cancel the schedule first
		return nil
	}
	r.impact.Entries++
	return encoded
}

// validate refuses what the next schema rejects and the current one accepts.
func (r reviewer) validate(stored, next json.RawMessage, refuse func(field, reason string)) {
	// The core's own fields are no part of a collection's schema: closing it does not remove them.
	stored, _ = splitCoreFields(r.before, stored)
	next, _ = splitCoreFields(r.after, next)
	known := map[validation.FieldError]bool{}
	for _, f := range fieldErrorsOf(r.before.validator.Validate(stored)) {
		known[validation.FieldError{Path: f.Path, Code: f.Code}] = true
	}
	incomplete := false
	for _, f := range fieldErrorsOf(r.after.validator.Validate(next)) {
		switch {
		case f.Code == "required":
			incomplete = true
		case known[validation.FieldError{Path: f.Path, Code: f.Code}]:
		// A field that the schema no longer allows.
		case f.Code == "additionalProperties" || f.Code == "propertyNames":
			refuse(strings.TrimPrefix(f.Path, "/"), "removed")
		default:
			refuse(strings.TrimPrefix(f.Path, "/"), f.Code)
		}
	}
	if incomplete {
		r.impact.Incomplete++
	}
}

func fieldErrorsOf(err error) []validation.FieldError {
	var invalid *validation.Error
	if errors.As(err, &invalid) {
		return invalid.Fields
	}
	return nil
}

func (r reviewer) apply(data map[string]any, op Migration, refuse func(field, reason string)) {
	path := strings.Split(op.Field, ".")
	walk(data, path, func(object map[string]any, key string) {
		value, held := object[key]
		switch op.Op {
		case DropField:
			delete(object, key)
		case FillField:
			if fallback := r.after.defaultOf(path); !held && fallback != nil {
				object[key] = fallback
			}
		case RenameField:
			if !held {
				return
			}
			if object[op.To] != nil {
				refuse(op.Field, "exists")
				return
			}
			object[op.To] = value
			delete(object, key)
		}
	})
}

// walk calls change on every object that holds the last key of the path, through groups and repeaters.
func walk(value any, path []string, change func(object map[string]any, key string)) {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			walk(item, path, change)
		}
	case map[string]any:
		if len(path) == 1 {
			change(v, path[0])
			return
		}
		walk(v[path[0]], path[1:], change)
	}
}

func decodeObject(raw json.RawMessage) (map[string]any, bool) {
	var out map[string]any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	return out, d.Decode(&out) == nil && out != nil
}

// defaultOf returns the default of the field at a path, or nil.
func (c compiledSchema) defaultOf(path []string) any {
	f, _ := c.model.Find(path)
	var value any
	d := json.NewDecoder(bytes.NewReader(f.Default))
	d.UseNumber()
	_ = d.Decode(&value) // no default decodes to nothing
	return value
}

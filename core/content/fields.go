package content

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
)

// FieldKind is the type of a field, as far as filtering is concerned. Data fields take theirs from the
// collection's JSON Schema, so no rule is written twice (AGENTS.md, "a single schema").
type FieldKind string

// The field kinds.
const (
	KindString  FieldKind = "string"
	KindNumber  FieldKind = "number"
	KindInteger FieldKind = "integer"
	KindBoolean FieldKind = "boolean"
	KindArray   FieldKind = "array"
	KindObject  FieldKind = "object"
	// KindAny is a field whose schema states no single type: only equality and existence apply.
	KindAny FieldKind = "any"
	// KindTime and KindID are the system timestamps and the entry ID.
	KindTime FieldKind = "time"
	KindID   FieldKind = "id"
)

var errUnsupportedOperator = errors.New("unsupported operator")

var operators = map[FieldKind][]Operator{
	KindString:  {Eq, Ne, In, Contains, Gt, Gte, Lt, Lte, Between, Exists},
	KindNumber:  {Eq, Ne, In, Gt, Gte, Lt, Lte, Between, Exists},
	KindInteger: {Eq, Ne, In, Gt, Gte, Lt, Lte, Between, Exists},
	KindBoolean: {Eq, Ne, Exists},
	KindArray:   {Contains, Exists},
	KindObject:  {Exists},
	KindAny:     {Eq, Ne, In, Exists},
	KindTime:    {Eq, Ne, In, Gt, Gte, Lt, Lte, Between},
	KindID:      {Eq, Ne, In},
}

// check verifies that the operator applies to the kind and that the value has the right shape.
func (k FieldKind) check(op Operator, value json.RawMessage) error {
	if op == Near {
		return fmt.Errorf("%w: vector similarity (near) is not available yet", errUnsupportedOperator)
	}
	if !slices.Contains(operators[k], op) {
		return fmt.Errorf("%w: %q does not apply to a %s field", errUnsupportedOperator, op, k)
	}
	switch op {
	case Exists:
		return expect(value, isBoolean, "a boolean")
	case In:
		return k.checkList(value, 1, maxInValues)
	case Between:
		return k.checkList(value, 2, 2)
	case Contains:
		if k == KindArray {
			return expect(value, isScalar, "a single value")
		}
	}
	return k.checkValue(value)
}

func (k FieldKind) checkList(value json.RawMessage, minimum, maximum int) error {
	var list []json.RawMessage
	if json.Unmarshal(value, &list) != nil || len(list) < minimum || len(list) > maximum {
		if minimum == maximum {
			return fmt.Errorf("expected an array of %d values", minimum)
		}
		return fmt.Errorf("expected an array of %d to %d values", minimum, maximum)
	}
	for _, item := range list {
		if err := k.checkValue(item); err != nil {
			return err
		}
	}
	return nil
}

var (
	uuidPattern    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	integerPattern = regexp.MustCompile(`^-?[0-9]+$`)
)

func (k FieldKind) checkValue(value json.RawMessage) error {
	switch k {
	case KindString:
		return expect(value, isString, "a string")
	case KindNumber:
		return expect(value, isNumber, "a number")
	case KindInteger:
		return expect(value, func(v json.RawMessage) bool { return isNumber(v) && integerPattern.Match(v) }, "an integer")
	case KindBoolean:
		return expect(value, isBoolean, "a boolean")
	case KindTime:
		return expect(value, isTime, "an RFC 3339 date and time")
	case KindID:
		return expect(value, func(v json.RawMessage) bool { return uuidPattern.MatchString(stringValue(v)) }, "an entry ID")
	}
	return expect(value, isScalar, "a single value")
}

func expect(value json.RawMessage, ok func(json.RawMessage) bool, what string) error {
	if !ok(bytes.TrimSpace(value)) {
		return fmt.Errorf("expected %s", what)
	}
	return nil
}

func isBoolean(v json.RawMessage) bool { return string(v) == "true" || string(v) == "false" }
func isString(v json.RawMessage) bool  { return len(v) > 0 && v[0] == '"' && json.Valid(v) }
func isScalar(v json.RawMessage) bool {
	return isBoolean(v) || isString(v) || isNumber(v)
}

func isNumber(v json.RawMessage) bool {
	var n json.Number
	return len(v) > 0 && v[0] != '"' && json.Unmarshal(v, &n) == nil
}

func isTime(v json.RawMessage) bool {
	_, err := time.Parse(time.RFC3339Nano, stringValue(v))
	return isString(v) && err == nil
}

// stringValue decodes a JSON string, or returns "" when v is not one.
func stringValue(v json.RawMessage) string {
	var s string
	_ = json.Unmarshal(v, &s)
	return s
}

// systemField describes a column every entry has, whatever its collection.
type systemField struct {
	kind     FieldKind
	sortable bool
}

// systemFields can be filtered, returned and, for some, sorted on. Their names are reserved: they take
// precedence over data fields of the same name.
var systemFields = map[string]systemField{
	"id":         {kind: KindID},
	"slug":       {kind: KindString, sortable: true},
	"locale":     {kind: KindString},
	"status":     {kind: KindString},
	"created_at": {kind: KindTime, sortable: true},
	"updated_at": {kind: KindTime, sortable: true},
}

// IsSystemField reports whether name is a column every entry has, rather than a data field.
func IsSystemField(name string) bool {
	_, ok := systemFields[name]
	return ok
}

// schemaFields reads field types from a collection's JSON Schema. Only "properties" and "type" are
// read; validation itself stays with core/validation.
type schemaFields struct {
	root fieldSchema
	// indexed are the top-level scalar fields the model marks as indexed (F-CONT-05): the ones entries
	// can be sorted on.
	indexed map[string]bool
}

type fieldSchema struct {
	Type       json.RawMessage        `json:"type"`
	Properties map[string]fieldSchema `json:"properties"`
}

func newSchemaFields(schema json.RawMessage) schemaFields {
	var root fieldSchema
	_ = json.Unmarshal(schema, &root) // the schema compiled, so it is JSON; a boolean schema has no fields
	return schemaFields{root: root}
}

// kind resolves a system field or a dot-separated data path.
func (f schemaFields) kind(name string) (FieldKind, bool) {
	if system, ok := systemFields[name]; ok {
		return system.kind, true
	}
	node, ok := f.lookup(name)
	if !ok {
		return "", false
	}
	return node.kind(), true
}

func (f schemaFields) lookup(name string) (fieldSchema, bool) {
	node := f.root
	for _, segment := range strings.Split(name, ".") {
		child, ok := node.Properties[segment]
		if !ok {
			return fieldSchema{}, false
		}
		node = child
	}
	return node, true
}

// sortable reports whether entries can be sorted on a data field: it is indexed, so the database has
// an index to read them in order from.
func (f schemaFields) sortable(name string) bool { return f.indexed[name] && f.hasTopLevel(name) }

func (f schemaFields) has(name string) bool {
	_, ok := f.lookup(name)
	return ok
}

func (f schemaFields) hasTopLevel(name string) bool {
	_, ok := f.root.Properties[name]
	return ok
}

// kind maps the JSON Schema "type" to a field kind; a nullable type ["string", "null"] is a string.
func (s fieldSchema) kind() FieldKind {
	var types []string
	var single string
	if json.Unmarshal(s.Type, &single) == nil {
		types = []string{single}
	} else {
		_ = json.Unmarshal(s.Type, &types)
	}
	types = slices.DeleteFunc(types, func(t string) bool { return t == "null" })
	if len(types) != 1 {
		return KindAny
	}
	if _, known := operators[FieldKind(types[0])]; !known {
		return KindAny
	}
	return FieldKind(types[0])
}

func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

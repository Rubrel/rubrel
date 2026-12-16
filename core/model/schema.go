package model

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"

	"github.com/rubrel/rubrel/core/validation"
)

// Keyword is the annotation that records the model inside the schema it compiles to, and
// SetsKeyword the one that records the fields its field sets had then.
const (
	Keyword     = "x-rubrel-model"
	SetsKeyword = "x-rubrel-sets"
)

type object = map[string]any

// The string formats, as patterns so that they are enforced without asserting "format".
const (
	datePattern     = `^[0-9]{4}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$`
	dateTimePattern = `^[0-9]{4}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])T([01][0-9]|2[0-3]):[0-5][0-9](:[0-5][0-9](\.[0-9]+)?)?(Z|[+-][0-9]{2}:[0-9]{2})?$`
	colorPattern    = `^#[0-9a-fA-F]{6}$`
	// linkPattern keeps script and data URLs out of links.
	linkPattern = `^(https?://|mailto:|tel:|/($|[^/\\])|#)[^\x00-\x20\x7f]*$`
	idPattern   = `^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`
)

// Compile checks the model and returns the JSON Schema 2020-12 of an entry's data.
func Compile(m Model, sets Sets) (json.RawMessage, error) {
	full, err := m.Expand(sets)
	if err != nil {
		return nil, err
	}
	if err := full.check(); err != nil {
		return nil, err
	}
	var schema object
	if len(full.Blueprints) == 1 {
		schema = objectSchema(full.Blueprints[0].Fields)
	} else if schema, err = blueprintSchema(full.Blueprints); err != nil {
		return nil, err
	}
	for key, value := range full.Extra {
		if _, set := schema[key]; !set {
			schema[key] = value
		}
	}
	schema["$schema"], schema[Keyword] = validation.Draft2020, m
	delete(schema, SetsKeyword)
	if used := m.SetsUsed(); len(used) > 0 {
		recorded := Sets{}
		for _, handle := range used {
			recorded[handle] = sets[handle]
		}
		schema[SetsKeyword] = recorded
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		return nil, invalid("%v", err)
	}
	return raw, nil
}

func objectSchema(fields []Field) object {
	properties, required, conditions := object{}, []string{}, []any{}
	for _, f := range fields {
		properties[f.Key] = property(f)
		switch {
		case !f.Required:
		case f.When == nil:
			required = append(required, f.Key)
		default:
			conditions = append(conditions, object{
				"if":   object{"required": []string{f.When.Field}, "properties": object{f.When.Field: object{"const": f.When.Equals}}},
				"then": object{"required": []string{f.Key}},
			})
		}
	}
	out := object{"type": "object", "additionalProperties": false, "properties": properties}
	if len(required) > 0 {
		out["required"] = required
	}
	if len(conditions) > 0 {
		out["allOf"] = conditions
	}
	return out
}

// blueprintSchema holds every blueprint in one schema: the root lists all the fields, for the queries,
// and each blueprint constrains its own when the entry names it.
func blueprintSchema(blueprints []Blueprint) (object, error) {
	keys := make([]string, len(blueprints))
	for i, b := range blueprints {
		keys[i] = b.Key
	}
	union := object{BlueprintKey: object{"type": "string", "enum": keys}}
	types := map[string]Type{}
	var branches []any
	for i, b := range blueprints {
		names := []string{BlueprintKey}
		for _, f := range b.Fields {
			names = append(names, f.Key)
			if before, shared := types[f.Key]; shared && before != f.Type {
				return nil, invalid("field %q has two types in two blueprints", f.Key)
			}
			types[f.Key] = f.Type
			union[f.Key] = summary(f)
		}
		then := objectSchema(b.Fields)
		then["properties"].(object)[BlueprintKey] = true
		delete(then, "additionalProperties")
		then["propertyNames"] = object{"enum": names}
		when := object{"properties": object{BlueprintKey: object{"const": b.Key}}}
		if i > 0 { // the first blueprint also takes the entries that name none
			when["required"] = []string{BlueprintKey}
		}
		branches = append(branches, object{"if": when, "then": then})
	}
	return object{"type": "object", "additionalProperties": false, "properties": union, "allOf": branches}, nil
}

// summary is what the root says of a field whose constraints sit in the blueprints.
func summary(f Field) object {
	full := property(f)
	out := object{}
	for _, key := range []string{"type", "title", "description"} {
		if v, ok := full[key]; ok {
			out[key] = v
		}
	}
	return out
}

func property(f Field) object {
	out := valueSchema(f)
	if f.Label != "" {
		out["title"] = f.Label
	}
	if f.Help != "" {
		out["description"] = f.Help
	}
	if len(f.Default) > 0 {
		out["default"] = f.Default
	}
	return out
}

// builders give the schema of each type's value that holds no field of its own.
var builders = map[Type]func(Field) object{
	Text:     textSchema,
	Textarea: textSchema,
	RichText: func(f Field) object {
		out := object{"$ref": validation.RichSchemaID, validation.InlineKeyword: "rich"}
		lengths(out, f)
		return out
	},
	Number: func(f Field) object {
		out := object{"type": "number"}
		if f.Integer {
			out["type"] = "integer"
		}
		put(out, "minimum", f.Min)
		put(out, "maximum", f.Max)
		return out
	},
	Boolean:  func(Field) object { return object{"type": "boolean"} },
	Date:     func(Field) object { return object{"type": "string", "pattern": datePattern} },
	DateTime: func(Field) object { return object{"type": "string", "pattern": dateTimePattern} },
	Color:    func(Field) object { return object{"type": "string", "pattern": colorPattern} },
	Select: func(f Field) object {
		values := make([]string, len(f.Options))
		for i, o := range f.Options {
			values[i] = o.Value
		}
		return many(f, object{"type": "string", "enum": values})
	},
	Reference: func(f Field) object { return many(f, object{"type": "string", "pattern": idPattern}) },
	// A media value is the ID of a file of the library (ADR 0049), alone or in a list.
	Media: func(f Field) object { return many(f, object{"type": "string", "pattern": idPattern}) },
	Link: func(Field) object {
		return closed([]string{"url"}, object{
			"url":   object{"type": "string", "pattern": linkPattern, "maxLength": 2048},
			"label": object{"type": "string", "maxLength": 200},
		})
	},
	Geolocation: func(Field) object {
		return closed([]string{"lat", "lng"}, object{
			"lat": object{"type": "number", "minimum": -90, "maximum": 90},
			"lng": object{"type": "number", "minimum": -180, "maximum": 180},
		})
	},
	Blocks: func(Field) object {
		return object{"type": "object", "required": []string{"type"},
			"properties": object{"type": object{"const": "doc"}, "content": object{"type": "array"}}}
	},
	JSON: func(Field) object { return object{} },
	Custom: func(f Field) object {
		out := object{}
		_ = json.Unmarshal(f.Schema, &out) // a boolean schema accepts anything
		return out
	},
}

func valueSchema(f Field) object {
	switch f.Type {
	case Group:
		return objectSchema(f.Fields)
	case Repeater:
		out := object{"type": "array", "items": objectSchema(f.Fields)}
		items(out, f)
		return out
	}
	return builders[f.Type](f)
}

func known(t Type) bool { return t == Group || t == Repeater || builders[t] != nil }

func textSchema(f Field) object {
	out := object{"type": "string"}
	lengths(out, f)
	if f.Required && f.MinLength == nil {
		out["minLength"] = 1 // an empty text is not a value
	}
	if f.Pattern != "" {
		out["pattern"] = f.Pattern
	}
	return out
}

func closed(required []string, properties object) object {
	return object{"type": "object", "additionalProperties": false, "required": required, "properties": properties}
}

func many(f Field, one object) object {
	if !f.Multiple {
		return one
	}
	out := object{"type": "array", "uniqueItems": true, "items": one}
	items(out, f)
	return out
}

func lengths(out object, f Field) {
	put(out, "minLength", f.MinLength)
	put(out, "maxLength", f.MaxLength)
}

func items(out object, f Field) {
	put(out, "minItems", f.MinItems)
	if f.Required && f.MinItems == nil {
		out["minItems"] = 1
	}
	put(out, "maxItems", f.MaxItems)
}

func put[T any](out object, key string, value *T) {
	if value != nil {
		out[key] = *value
	}
}

func (m Model) check() error {
	if len(m.Blueprints) == 0 {
		return invalid("a collection needs a blueprint")
	}
	seen := map[string]bool{}
	for _, b := range m.Blueprints {
		if !blueprintPattern.MatchString(b.Key) || seen[b.Key] {
			return invalid("blueprint key %q must be a unique lowercase slug", b.Key)
		}
		seen[b.Key] = true
		if err := checkFields(b.Fields, 0); err != nil {
			return err
		}
	}
	return nil
}

func checkFields(fields []Field, depth int) error {
	keys := map[string]bool{}
	for _, f := range fields {
		switch {
		case !keyPattern.MatchString(f.Key):
			return invalid("field key %q: use letters, digits, hyphens and underscores, a letter first", f.Key)
		case keys[f.Key]:
			return invalid("two fields are named %q", f.Key)
		case depth == 0 && slices.Contains(reserved, f.Key):
			return invalid("field key %q is taken by every entry", f.Key)
		case !known(f.Type):
			return invalid("field %q: unknown type %q", f.Key, f.Type)
		}
		keys[f.Key] = true
		if f.Shared && depth > 0 {
			return invalid("field %q: only a top-level field is the same in every language", f.Key)
		}
		if err := checkSettings(f); err != nil {
			return err
		}
		if err := checkFields(f.Fields, depth+1); err != nil {
			return err
		}
	}
	return checkConditions(fields, keys)
}

func checkConditions(fields []Field, keys map[string]bool) error {
	for _, f := range fields {
		if w := f.When; w != nil && (!keys[w.Field] || w.Field == f.Key || !json.Valid(w.Equals)) {
			return invalid("field %q: its condition must compare another field of the same level with a value", f.Key)
		}
	}
	return nil
}

func checkSettings(f Field) error {
	switch {
	case f.Type == Select && len(f.Options) == 0:
		return invalid("field %q: a choice list needs options", f.Key)
	case f.Type == Reference && len(f.To) == 0:
		return invalid("field %q: a reference needs a target collection", f.Key)
	case f.Accept != "" && (f.Type != Media || f.Accept != AcceptImage):
		return invalid("field %q: only a media field takes a kind of file, and only %q", f.Key, AcceptImage)
	case (f.Type == Group || f.Type == Repeater) && len(f.Fields) == 0:
		return invalid("field %q needs fields of its own", f.Key)
	}
	return checkDefault(f)
}

// checkDefault refuses a default the field itself would refuse.
func checkDefault(f Field) error {
	if len(f.Default) == 0 {
		return nil
	}
	raw, err := json.Marshal(valueSchema(f))
	if err == nil {
		var schema *validation.Schema
		if schema, err = validation.Compile(raw); err == nil {
			err = schema.Validate(f.Default)
		}
	}
	if err != nil {
		return invalid("field %q: its default is not a valid value: %v", f.Key, err)
	}
	return nil
}

// Read returns the model of a schema: the one recorded in it, or one derived from a hand-written
// schema, where a property no type describes exactly stays custom and is kept as written.
func Read(schema json.RawMessage) Model {
	var top map[string]json.RawMessage
	if json.Unmarshal(schema, &top) != nil {
		top = map[string]json.RawMessage{}
	}
	var recorded Model
	if raw, ok := top[Keyword]; ok && json.Unmarshal(raw, &recorded) == nil && len(recorded.Blueprints) > 0 {
		return recorded
	}
	var properties map[string]json.RawMessage
	_ = json.Unmarshal(top["properties"], &properties)
	var required []string
	_ = json.Unmarshal(top["required"], &required)
	keys := make([]string, 0, len(properties))
	for key := range properties {
		keys = append(keys, key)
	}
	// JSONB keeps no order: the title leads, the rest follows the alphabet.
	slices.SortFunc(keys, compareKeys)
	fields := make([]Field, 0, len(keys))
	for _, key := range keys {
		fields = append(fields, derive(key, properties[key], slices.Contains(required, key)))
	}
	for _, key := range []string{"$schema", "type", "properties", "required", "additionalProperties", Keyword, SetsKeyword} {
		delete(top, key)
	}
	if len(top) == 0 {
		top = nil
	}
	return Model{Blueprints: []Blueprint{{Key: "default", Fields: fields}}, Extra: top}
}

func compareKeys(a, b string) int {
	switch {
	case a == b:
		return 0
	case a == "title" || (b != "title" && a < b):
		return -1
	}
	return 1
}

// Expanded returns the fields a schema was compiled with, its field sets inlined.
func Expanded(schema json.RawMessage) Model {
	m := Read(schema)
	var recorded struct {
		Sets Sets `json:"x-rubrel-sets"`
	}
	_ = json.Unmarshal(schema, &recorded) // a schema that records no set includes none
	full, err := m.Expand(recorded.Sets)
	if err != nil {
		return m // a hand-edited record: the references stay, and name no field
	}
	return full
}

// derive names the type whose schema is exactly the property's.
func derive(key string, raw json.RawMessage, required bool) Field {
	var p struct {
		Type      string `json:"type"`
		Title     string `json:"title"`
		Help      string `json:"description"`
		MinLength *int   `json:"minLength"`
		MaxLength *int   `json:"maxLength"`
	}
	_ = json.Unmarshal(raw, &p)
	base := Field{Key: key, Label: p.Title, Help: p.Help, Required: required, MinLength: p.MinLength, MaxLength: p.MaxLength}
	var kind Type
	switch p.Type {
	case "string":
		kind = Text
	case "number", "integer":
		kind = Number
	case "boolean":
		kind = Boolean
	case "object":
		kind = Blocks
	}
	if kind != "" {
		f := base
		f.Type, f.Integer = kind, p.Type == "integer"
		shape := f
		shape.Required = false // requiredness sits beside the property
		if same(property(shape), raw) {
			return f
		}
	}
	return Field{Key: key, Type: Custom, Label: p.Title, Help: p.Help, Required: required, Schema: raw}
}

func same(built object, raw json.RawMessage) bool {
	encoded, err := json.Marshal(built)
	var a, b any
	return err == nil && decode(encoded, &a) && decode(raw, &b) && reflect.DeepEqual(a, b)
}

func decode(raw []byte, into *any) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	return d.Decode(into) == nil
}

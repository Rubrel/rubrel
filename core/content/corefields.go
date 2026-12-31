package content

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/rubrel/rubrel/core/validation"
)

// coreField is an entry field the core defines next to those of the collection: being part of the data,
// it is revised, published and restricted by field rules like any other field. A collection whose schema
// declares a property of that name keeps its own meaning of it.
type coreField struct {
	name   string
	schema *validation.Schema
	source json.RawMessage
}

var coreFields = []coreField{
	{SEOField, seoSchema, seoSchemaJSON},
	{RelatedField, relatedSchema, relatedSchemaJSON},
	{AIField, aiSchema, aiSchemaJSON},
}

// mustCompile compiles a schema that ships in the binary: one that does not compile fails every test of
// this package.
func mustCompile(source json.RawMessage) *validation.Schema {
	s, err := validation.Compile(source)
	if err != nil {
		panic(err)
	}
	return s
}

// coreValue reads a core field of an entry's data, the zero value when there is none or it has another shape.
func coreValue[T any](data json.RawMessage, name string, schema *validation.Schema) T {
	var fields map[string]json.RawMessage
	var value, none T
	if json.Unmarshal(data, &fields) != nil || schema.Validate(fields[name]) != nil {
		return none
	}
	_ = json.Unmarshal(fields[name], &value) // the schema accepted it, so it decodes
	return value
}

// splitCoreFields takes the core's fields out of an entry's data: what is left is the collection's.
func splitCoreFields(schema compiledSchema, data json.RawMessage) (rest json.RawMessage, core map[string]json.RawMessage) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return data, nil
	}
	core = map[string]json.RawMessage{}
	for _, f := range coreFields {
		if value, given := fields[f.name]; given && !schema.fields.hasTopLevel(f.name) {
			core[f.name] = value
			delete(fields, f.name)
		}
	}
	if len(core) == 0 {
		return data, nil
	}
	rest, _ = json.Marshal(fields) // decoded values always encode
	return rest, core
}

// validateData checks data against a collection's schema, and the core's fields against the core's.
func validateData(schema compiledSchema, data json.RawMessage) error {
	rest, core := splitCoreFields(schema, data)
	err := schema.validator.Validate(rest)
	for _, f := range coreFields {
		if value, given := core[f.name]; given {
			err = merged(err, under("/"+f.name, f.schema.Validate(value)))
		}
	}
	return err
}

// SchemaWithCoreFields is a collection's JSON Schema with the named core fields that validateData accepts
// next to it, for whoever is told what an entry's data may hold. A field the collection declares itself is
// left alone, and a schema that is not an object is returned as it is.
func SchemaWithCoreFields(schema json.RawMessage, names ...string) json.RawMessage {
	var root, properties map[string]json.RawMessage
	if json.Unmarshal(schema, &root) != nil || root == nil {
		return schema
	}
	_ = json.Unmarshal(root["properties"], &properties) // a schema without properties declares none
	if properties == nil {
		properties = map[string]json.RawMessage{}
	}
	added := false
	for _, f := range coreFields {
		if _, own := properties[f.name]; own || !slices.Contains(names, f.name) {
			continue
		}
		var field map[string]json.RawMessage
		_ = json.Unmarshal(f.source, &field) // compiled above, so it decodes
		// Inside another schema they would name a document of its own.
		delete(field, "$schema")
		delete(field, "$id")
		properties[f.name], _ = json.Marshal(field) // decoded values always encode
		added = true
	}
	if !added {
		return schema
	}
	root["properties"], _ = json.Marshal(properties)
	out, _ := json.Marshal(root)
	return out
}

// under puts the paths of a validation error below prefix.
func under(prefix string, err error) error {
	var invalid *validation.Error
	if !errors.As(err, &invalid) {
		return err
	}
	fields := make([]validation.FieldError, len(invalid.Fields))
	for i, f := range invalid.Fields {
		f.Path = prefix + f.Path
		fields[i] = f
	}
	return &validation.Error{Fields: fields}
}

// merged joins the field errors of two validations.
func merged(a, b error) error {
	var first, second *validation.Error
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	case errors.As(a, &first) && errors.As(b, &second):
		return &validation.Error{Fields: append(append([]validation.FieldError{}, first.Fields...), second.Fields...)}
	}
	return fmt.Errorf("%w; %w", a, b)
}

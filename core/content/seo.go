package content

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/rubrel/rubrel/core/validation"
)

// SEOField is the entry field that holds what search engines and agents are told about an entry
// (F-SEO-01, ADR 0051). Being part of the data, it follows the publication workflow: it is revised,
// published and restricted by field rules like any other field. A collection whose schema declares a
// property of that name keeps its own meaning of it.
const SEOField = "seo"

//go:embed seo.schema.json
var seoSchemaJSON []byte

// seoSchema ships in the binary: a schema that does not compile fails every test of this package.
var seoSchema = func() *validation.Schema {
	s, err := validation.Compile(seoSchemaJSON)
	if err != nil {
		panic(err)
	}
	return s
}()

// SEO is what an entry says of itself to search engines and agents. An empty value means the default.
type SEO struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Canonical   string `json:"canonical"`
	NoIndex     bool   `json:"noindex"`
}

// SEOOf reads the SEO field of an entry's data. Data without one, or with a collection's own "seo"
// of another shape, gives the zero value.
func SEOOf(data json.RawMessage) SEO {
	var fields struct {
		SEO json.RawMessage `json:"seo"`
	}
	var seo SEO
	if json.Unmarshal(data, &fields) != nil || seoSchema.Validate(fields.SEO) != nil {
		return SEO{}
	}
	_ = json.Unmarshal(fields.SEO, &seo) // the schema accepted it, so it decodes
	return seo
}

// validateData checks data against a collection's schema, and its SEO field against the core's.
func validateData(schema compiledSchema, data json.RawMessage) error {
	var fields map[string]json.RawMessage
	seo, given := json.RawMessage(nil), false
	if !schema.fields.hasTopLevel(SEOField) && json.Unmarshal(data, &fields) == nil {
		seo, given = fields[SEOField]
	}
	if !given {
		return schema.validator.Validate(data)
	}
	delete(fields, SEOField)
	rest, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	return merged(schema.validator.Validate(rest), under("/"+SEOField, seoSchema.Validate(seo)))
}

// SchemaWithSEO is a collection's JSON Schema with the SEO field that validateData accepts next to it,
// for whoever is told what an entry's data may hold. A collection that declares its own property of
// that name, and a schema that is not an object, are returned as they are.
func SchemaWithSEO(schema json.RawMessage) json.RawMessage {
	var root, properties map[string]json.RawMessage
	if json.Unmarshal(schema, &root) != nil || root == nil {
		return schema
	}
	_ = json.Unmarshal(root["properties"], &properties) // a schema without properties declares none
	if _, own := properties[SEOField]; own {
		return schema
	}
	if properties == nil {
		properties = map[string]json.RawMessage{}
	}
	var field map[string]json.RawMessage
	_ = json.Unmarshal(seoSchemaJSON, &field) // compiled above, so it decodes
	// Inside another schema they would name a document of its own.
	delete(field, "$schema")
	delete(field, "$id")
	properties[SEOField], _ = json.Marshal(field) // decoded values always encode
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

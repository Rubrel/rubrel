package capability

// The only file that imports the JSON Schema library (ADR 0004): replacing it touches nothing else.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// schema is a compiled JSON Schema (draft 2020-12) together with its compact source.
type schema struct {
	source   json.RawMessage
	compiled *jsonschema.Schema
}

// refuseLoader makes every external $ref a compile error: a capability schema is self-contained, and
// compiling it must never read a file or the network.
type refuseLoader struct{}

func (refuseLoader) Load(url string) (any, error) {
	return nil, fmt.Errorf("external reference %q: capability schemas must be self-contained", url)
}

// compileSchema checks that source is a valid JSON Schema whose root describes a JSON object, as MCP
// requires for tool inputs and structured outputs.
func compileSchema(location, source string) (*schema, error) {
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(source)); err != nil {
		return nil, fmt.Errorf("not valid JSON: %w", err)
	}
	var root struct {
		Type any `json:"type"`
	}
	if err := json.Unmarshal(compact.Bytes(), &root); err != nil || root.Type != "object" {
		return nil, errors.New(`the root must declare "type": "object"`)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(compact.Bytes()))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.UseLoader(refuseLoader{})
	if err := c.AddResource(location, doc); err != nil {
		return nil, err
	}
	compiled, err := c.Compile(location)
	if err != nil {
		return nil, err
	}
	return &schema{source: compact.Bytes(), compiled: compiled}, nil
}

// validate checks a JSON document against the schema.
func (s *schema) validate(document []byte) error {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(document))
	if err != nil {
		return fmt.Errorf("not valid JSON: %w", err)
	}
	return s.compiled.Validate(doc)
}

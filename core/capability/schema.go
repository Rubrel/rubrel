package capability

// Capability schemas are compiled and checked by core/validation, the only package that wraps the JSON
// Schema library (ADR 0004); this file adds the rules MCP sets on tool schemas.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/rubrel/rubrel/core/validation"
)

// schema is a compiled JSON Schema (draft 2020-12) together with its compact source.
type schema struct {
	source   json.RawMessage
	compiled *validation.Schema
}

// compileSchema checks that source is a valid, self-contained JSON Schema whose root describes a JSON
// object, as MCP requires for tool inputs and structured outputs. Compiling never reads a file or the
// network: validation refuses every external $ref.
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
	compiled, err := validation.Compile(compact.Bytes())
	if err != nil {
		if strings.Contains(err.Error(), "external reference") {
			return nil, fmt.Errorf("%s: capability schemas must be self-contained: %w", location, err)
		}
		return nil, fmt.Errorf("%s: %w", location, err)
	}
	return &schema{source: compact.Bytes(), compiled: compiled}, nil
}

// validate checks a JSON document against the schema.
func (s *schema) validate(document []byte) error {
	return s.compiled.Validate(document)
}

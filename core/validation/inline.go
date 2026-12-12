package validation

import (
	"fmt"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/message"
)

// The x-rubrel-inline keyword (ADR 0040) marks a block prop that editors type in the canvas, inside the
// block's rendering. "text" is plain text on one line: a string with no line break. The standard
// maxLength, minLength and required keywords apply to it as usual. The editor's schema reader accepts the
// same keyword and values, and rejects any other.

const inlineVocabularyURL = "urn:rubrel:vocabulary:inline"

// InlineKeyword is the schema keyword that marks an inline prop.
const InlineKeyword = "x-rubrel-inline"

// inlineVocabulary registers the keyword with the compiler. Its schema checks the keyword's own syntax
// when a block schema is compiled.
func inlineVocabulary() (*jsonschema.Vocabulary, error) {
	meta, err := jsonschema.UnmarshalJSON(strings.NewReader(`{
		"properties": {"` + InlineKeyword + `": {"enum": ["text"]}}
	}`))
	if err != nil {
		return nil, err
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(inlineVocabularyURL, meta); err != nil {
		return nil, err
	}
	schema, err := compiler.Compile(inlineVocabularyURL)
	if err != nil {
		return nil, err
	}
	return &jsonschema.Vocabulary{URL: inlineVocabularyURL, Schema: schema, Compile: compileInline}, nil
}

type inlineText struct{}

func compileInline(_ *jsonschema.CompilerContext, obj map[string]any) (jsonschema.SchemaExt, error) {
	kind, ok := obj[InlineKeyword]
	if !ok {
		return nil, nil
	}
	if kind != "text" {
		return nil, fmt.Errorf("%s: unknown kind %v", InlineKeyword, kind)
	}
	if obj["type"] != "string" || obj["enum"] != nil || obj["format"] != nil {
		return nil, fmt.Errorf("%s \"text\" needs a string with no enum or format", InlineKeyword)
	}
	return inlineText{}, nil
}

// lineBreaks are the characters that end a line in a one-line text.
const lineBreaks = "\r\n  "

func (inlineText) Validate(ctx *jsonschema.ValidatorContext, v any) {
	if text, ok := v.(string); ok && strings.ContainsAny(text, lineBreaks) {
		ctx.AddError(&inlineLineBreak{})
	}
}

// inlineLineBreak is the error of a one-line text that holds a line break.
type inlineLineBreak struct{}

func (*inlineLineBreak) KeywordPath() []string { return []string{InlineKeyword} }

func (*inlineLineBreak) LocalizedString(p *message.Printer) string {
	return p.Sprintf("must be one line of text, without a line break")
}

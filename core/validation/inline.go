package validation

import (
	"fmt"
	"strings"
	"sync"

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
// when a block schema is compiled. The meta-schema is a constant of this package: it cannot fail to
// compile, so a mistake in it panics at start-up and the tests catch it.
var inlineVocabulary = sync.OnceValue(func() *jsonschema.Vocabulary {
	meta := map[string]any{"properties": map[string]any{InlineKeyword: map[string]any{"enum": []any{"text"}}}}
	compiler := jsonschema.NewCompiler()
	must(compiler.AddResource(inlineVocabularyURL, meta))
	return &jsonschema.Vocabulary{URL: inlineVocabularyURL, Schema: compiler.MustCompile(inlineVocabularyURL), Compile: compileInline}
})

// must panics on an error of a constant: a mistake in this file shows when the tests run.
func must(err error) {
	if err != nil {
		panic(err)
	}
}

type inlineText struct{}

func compileInline(_ *jsonschema.CompilerContext, obj map[string]any) (jsonschema.SchemaExt, error) {
	if _, ok := obj[InlineKeyword]; !ok {
		return nil, nil
	}
	// The vocabulary's schema has already refused any other kind.
	if obj["type"] != "string" || obj["enum"] != nil || obj["format"] != nil || obj["x-rubrel-token"] != nil || obj["x-rubrel-widget"] != nil {
		return nil, fmt.Errorf("%s \"text\" needs a string with no enum, format, token or widget", InlineKeyword)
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

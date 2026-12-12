package validation

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/rubrel/rubrel/core/richtext"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/message"
)

// The x-rubrel-inline keyword (ADR 0040) marks a block prop that editors type in the canvas, inside the
// block's rendering. "text" is plain text on one line: a string with no line break, to which maxLength,
// minLength and required apply as usual. "rich" is a $ref to urn:rubrel:schema:inline-rich: the same
// three keywords apply to its plain text. The editor's schema reader accepts the same keyword and values,
// and rejects any other.

const inlineVocabularyURL = "urn:rubrel:vocabulary:inline"

// InlineKeyword is the schema keyword that marks an inline prop.
const InlineKeyword = "x-rubrel-inline"

// RichSchemaID is the core schema of rich text, resolved without any network access.
const RichSchemaID = "urn:rubrel:schema:inline-rich"

//go:embed inline-rich.schema.json
var richSchema []byte

var inlineVocabulary = sync.OnceValue(func() *jsonschema.Vocabulary {
	meta := map[string]any{"properties": map[string]any{InlineKeyword: map[string]any{"enum": []any{"text", "rich"}}}}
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
	kind, ok := obj[InlineKeyword]
	if !ok {
		// An object: its required rich props must hold some text, which "required" alone does not say.
		return requiredRich(obj), nil
	}
	if obj["enum"] != nil || obj["format"] != nil || obj["x-rubrel-token"] != nil || obj["x-rubrel-widget"] != nil {
		return nil, fmt.Errorf("%s takes no enum, format, token or widget", InlineKeyword)
	}
	// The vocabulary's schema has already refused any other kind.
	if kind == "rich" {
		if obj["$ref"] != RichSchemaID || obj["type"] != nil {
			return nil, fmt.Errorf("%s \"rich\" needs a $ref to %s and no type", InlineKeyword, RichSchemaID)
		}
		return inlineRich{min: length(obj["minLength"], 0), max: length(obj["maxLength"], math.MaxInt)}, nil
	}
	if obj["type"] != "string" {
		return nil, fmt.Errorf("%s \"text\" needs a string", InlineKeyword)
	}
	return inlineText{}, nil
}

// length reads a length keyword, already checked by the meta-schema to be a whole number.
func length(value any, fallback int) int {
	if number, ok := value.(json.Number); ok {
		if n, err := number.Float64(); err == nil && n < math.MaxInt32 {
			return int(n)
		}
	}
	return fallback
}

type inlineRich struct{ min, max int }

func (r inlineRich) Validate(ctx *jsonschema.ValidatorContext, v any) {
	if _, ok := v.([]any); !ok {
		return // The referred schema reports the type.
	}
	n := utf8.RuneCountInString(richtext.PlainText(v))
	if n < r.min {
		ctx.AddError(&kind.MinLength{Got: n, Want: r.min})
	}
	if n > r.max {
		ctx.AddError(&kind.MaxLength{Got: n, Want: r.max})
	}
}

type richRequired []string

func requiredRich(obj map[string]any) jsonschema.SchemaExt {
	required, _ := obj["required"].([]any)
	properties, _ := obj["properties"].(map[string]any)
	var names richRequired
	for _, item := range required {
		name, _ := item.(string)
		property, _ := properties[name].(map[string]any)
		if property[InlineKeyword] == "rich" {
			names = append(names, name)
		}
	}
	if names == nil {
		return nil
	}
	return names
}

func (names richRequired) Validate(ctx *jsonschema.ValidatorContext, v any) {
	object, ok := v.(map[string]any)
	if !ok {
		return
	}
	var empty []string
	for _, name := range names {
		// A missing property is reported by "required" itself.
		if value, held := object[name].([]any); held && richtext.PlainText(value) == "" {
			empty = append(empty, name)
		}
	}
	if empty != nil {
		ctx.AddError(&kind.Required{Missing: empty})
	}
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

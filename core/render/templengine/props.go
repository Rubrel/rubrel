package templengine

import (
	"strings"

	"github.com/rubrel/rubrel/core/richtext"
)

// The decoders of the generated props: an attr that is missing, null or of another type is the
// default, as in the React engine.

// DecodeString reads a string attr.
func DecodeString(attrs map[string]any, key, def string) string {
	if v, ok := attrs[key].(string); ok {
		return v
	}
	return def
}

// DecodeBool reads a boolean attr.
func DecodeBool(attrs map[string]any, key string, def bool) bool {
	if v, ok := attrs[key].(bool); ok {
		return v
	}
	return def
}

// DecodeInt reads an integer attr; JSON numbers arrive as float64, and only whole ones count.
func DecodeInt(attrs map[string]any, key string, def int) int {
	if v, ok := attrs[key].(float64); ok && v == float64(int(v)) {
		return int(v)
	}
	return def
}

// DecodeFloat reads a number attr.
func DecodeFloat(attrs map[string]any, key string, def float64) float64 {
	if v, ok := attrs[key].(float64); ok {
		return v
	}
	return def
}

// Rich is the text of a rich prop (ADR 0040), in its one stored form.
type Rich = []richtext.Node

// DecodeRich reads a rich attr as the React engine does: the stored form of whatever it holds, a plain
// string being one unmarked run.
func DecodeRich(attrs map[string]any, key string) Rich {
	v := attrs[key]
	if text, ok := v.(string); ok {
		v = []any{map[string]any{"type": "text", "text": text}}
	}
	return richtext.Read(v)
}

// isWebLink tells the links that leave the site.
func isWebLink(href string) bool {
	lower := strings.ToLower(href)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

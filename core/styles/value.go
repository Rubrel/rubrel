// Package styles holds the block style model of ADR 0042 and the theme style file of ADR 0043:
// loading and checking a theme's styles.json, the grammar of stored style values, block supports and
// the generated preset stylesheet.
//
// No stored string ever reaches CSS as it is: values are parsed into parts (a token name, a number
// and a unit, a colour) and the CSS is written from those parts.
package styles

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The grammars below are the single source of these rules: the JSON Schemas of this package repeat
// them as patterns, and a test fails when the two disagree.
const (
	// NamePattern matches token, breakpoint and block style names.
	NamePattern = `^[a-z][a-z0-9-]{0,39}$`
	// LengthPattern matches a custom length stored in content: a number and a unit, or a bare zero.
	LengthPattern = `^-?(?:0|[0-9]{1,4}(?:\.[0-9]{1,3})?(?:px|rem|em|%|vh|vw|svh|ch))$`
	// ColorPattern matches a custom colour stored in content: hexadecimal only.
	ColorPattern = `^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`
)

var (
	namePattern   = regexp.MustCompile(NamePattern)
	lengthPattern = regexp.MustCompile(LengthPattern)
	colorPattern  = regexp.MustCompile(ColorPattern)
	lengthParts   = regexp.MustCompile(`^(-?[0-9.]+)([a-z%]*)$`)
)

// Kind tells the three forms of a stored value apart; each starts with a different character.
type Kind int

const (
	// Token is the name of a preset from the theme's scales ("space-4").
	Token Kind = iota + 1
	// Length is a custom length ("24rem").
	Length
	// Color is a custom hexadecimal colour ("#0a5c7a").
	Color
)

// Value is one parsed style value.
type Value struct {
	Kind Kind
	// Name is the token name (Token only).
	Name string
	// Number and Unit make a Length; Unit is empty for a bare zero.
	Number float64
	Unit   string
	// Hex is the lowercase colour without "#" (Color only).
	Hex string
}

// ParseValue reads one stored style value. It never accepts a CSS function, a keyword outside the
// token grammar, a space or a quote.
func ParseValue(s string) (Value, error) {
	switch {
	case namePattern.MatchString(s):
		return Value{Kind: Token, Name: s}, nil
	case lengthPattern.MatchString(s):
		parts := lengthParts.FindStringSubmatch(s)
		number, err := strconv.ParseFloat(parts[1], 64)
		if err != nil {
			return Value{}, fmt.Errorf("invalid length %q: %w", s, err)
		}
		return Value{Kind: Length, Number: number, Unit: parts[2]}, nil
	case colorPattern.MatchString(s):
		return Value{Kind: Color, Hex: strings.ToLower(s[1:])}, nil
	}
	return Value{}, fmt.Errorf("%q is neither a token name, a length nor a hexadecimal colour", s)
}

// IsCustom reports whether the value is a custom length or colour rather than a preset.
func (v Value) IsCustom() bool { return v.Kind == Length || v.Kind == Color }

// String writes the value back in its canonical stored form.
func (v Value) String() string {
	switch v.Kind {
	case Token:
		return v.Name
	case Length:
		if v.Number == 0 {
			return "0" + v.Unit // never "-0"
		}
		return strconv.FormatFloat(v.Number, 'f', -1, 64) + v.Unit
	case Color:
		return "#" + v.Hex
	}
	return ""
}

// CSS writes a custom value as CSS. Tokens are written by the caller, which knows their scale.
func (v Value) CSS() string {
	if v.Kind == Token {
		return ""
	}
	return v.String()
}

// Pixels returns the length in CSS pixels, counting rem and em as 16 px, for comparisons against a
// theme's limits. Other units return ok=false.
func (v Value) Pixels() (px float64, ok bool) {
	switch {
	case v.Kind != Length:
		return 0, false
	case v.Unit == "px", v.Number == 0:
		return v.Number, true
	case v.Unit == "rem", v.Unit == "em":
		return v.Number * 16, true
	}
	return 0, false
}

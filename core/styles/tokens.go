package styles

import (
	"fmt"
	"regexp"
	"strings"
)

// Token values are written by theme authors. Themes are trusted code (ADR 0041), but each value is
// still checked against the grammar of its scale, so that a typo stops startup instead of breaking
// the stylesheet, and so that no value can close a rule (";", "{", "}") or open a string or comment.

// lengthUnits are the units a theme's length expressions may use.
const lengthUnits = `px|rem|em|%|vh|vw|svh|dvh|lvh|ch|ex|vmin|vmax|cqi`

var (
	expressionToken = regexp.MustCompile(`^\s*(?:(clamp|min|max|calc)\(|\(|\)|,|[+*/]|-?(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)(?:` + lengthUnits + `)?|-)`)
	plainNumber     = regexp.MustCompile(`^(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)$`)
	familyName      = regexp.MustCompile(`^(?:"[A-Za-z0-9 -]{1,60}"|[A-Za-z][A-Za-z0-9-]{0,39})$`)
	shadowLength    = regexp.MustCompile(`^-?(?:0|[0-9]{1,3}(?:\.[0-9]{1,2})?(?:px|rem|em))$`)
)

// checkLength accepts a length, or clamp(), min(), max() and calc() over lengths and numbers, with
// balanced parentheses.
func checkLength(s string) error {
	if strings.TrimSpace(s) == "" {
		return fmt.Errorf("empty length")
	}
	if strings.Contains(s, "/*") || strings.Contains(s, "*/") {
		return fmt.Errorf("%q contains a comment marker", s)
	}
	depth, rest := 0, s
	for strings.TrimSpace(rest) != "" {
		match := expressionToken.FindString(rest)
		if match == "" {
			return fmt.Errorf("%q is not a length expression (lengths, numbers, clamp, min, max, calc)", s)
		}
		token := strings.TrimSpace(match)
		switch {
		case strings.HasSuffix(token, "("):
			depth++
		case token == ")":
			depth--
		}
		if depth < 0 {
			return fmt.Errorf("%q has an unbalanced parenthesis", s)
		}
		rest = rest[len(match):]
	}
	if depth != 0 {
		return fmt.Errorf("%q has an unbalanced parenthesis", s)
	}
	return nil
}

// checkLineHeight accepts a unitless number or a length.
func checkLineHeight(s string) error {
	if plainNumber.MatchString(s) {
		return nil
	}
	return checkLength(s)
}

// checkFontFamily accepts a comma-separated list of quoted family names or bare identifiers.
func checkFontFamily(s string) error {
	for _, family := range strings.Split(s, ",") {
		if !familyName.MatchString(strings.TrimSpace(family)) {
			return fmt.Errorf("%q is not a font stack (quoted names or identifiers, separated by commas)", s)
		}
	}
	return nil
}

// checkColor accepts a hexadecimal colour.
func checkColor(s string) error {
	if !colorPattern.MatchString(s) {
		return fmt.Errorf("%q is not a hexadecimal colour", s)
	}
	return nil
}

// checkShadow accepts comma-separated shadows, each of two to four lengths, an optional "inset" and
// an optional hexadecimal colour.
func checkShadow(s string) error {
	for _, shadow := range strings.Split(s, ",") {
		lengths := 0
		for _, part := range strings.Fields(shadow) {
			switch {
			case part == "inset", colorPattern.MatchString(part):
			case shadowLength.MatchString(part):
				lengths++
			default:
				return fmt.Errorf("%q is not a shadow (lengths, inset, a hexadecimal colour)", s)
			}
		}
		if lengths < 2 || lengths > 4 {
			return fmt.Errorf("%q needs two to four lengths per shadow", s)
		}
	}
	return nil
}

// scaleCheck is the grammar of each scale's token values.
var scaleCheck = map[string]func(string) error{
	"spacing":     checkLength,
	"fontSize":    checkLength,
	"lineHeight":  checkLineHeight,
	"fontFamily":  checkFontFamily,
	"color":       checkColor,
	"radius":      checkLength,
	"borderWidth": checkLength,
	"shadow":      checkShadow,
}

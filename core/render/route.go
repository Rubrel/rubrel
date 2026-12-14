package render

import (
	"regexp"
	"slices"
	"strings"

	"github.com/rubrel/rubrel/core/content"
)

// Pattern is a collection's URL pattern, such as "/blog/{slug}" or "/{locale}/news/{slug}". It has
// literal segments and the placeholders {slug} (required, once) and {locale} (optional, once).
type Pattern struct {
	segments []string
}

var literalSegment = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// ParsePattern reads a URL pattern; ok is false for an empty or malformed one, which makes the
// collection unroutable rather than guessing what was meant.
func ParsePattern(s string) (p Pattern, ok bool) {
	if !strings.HasPrefix(s, "/") || len(s) > 200 {
		return Pattern{}, false
	}
	seen := map[string]bool{}
	for _, segment := range strings.Split(strings.TrimPrefix(s, "/"), "/") {
		switch {
		case segment == "{slug}" || segment == "{locale}":
			if seen[segment] {
				return Pattern{}, false
			}
			seen[segment] = true
		case !literalSegment.MatchString(segment):
			return Pattern{}, false
		}
		p.segments = append(p.segments, segment)
	}
	return p, seen["{slug}"]
}

// Match returns the placeholders of a path the pattern matches. Placeholder values are single path
// segments; the content service checks them against their grammar.
func (p Pattern) Match(path string) (map[string]string, bool) {
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) != len(p.segments) {
		return nil, false
	}
	params := map[string]string{}
	for i, segment := range p.segments {
		switch {
		case segment == "{slug}" || segment == "{locale}":
			if parts[i] == "" {
				return nil, false
			}
			params[strings.Trim(segment, "{}")] = parts[i]
		case segment != parts[i]:
			return nil, false
		}
	}
	return params, true
}

// Localized reports whether the address carries the locale. Without it, only entries in the default
// locale have a page.
func (p Pattern) Localized() bool { return slices.Contains(p.segments, "{locale}") }

// Path is the URL of an entry under the pattern.
func (p Pattern) Path(e content.Entry) string {
	parts := make([]string, len(p.segments))
	for i, segment := range p.segments {
		switch segment {
		case "{slug}":
			parts[i] = e.Slug
		case "{locale}":
			parts[i] = e.Locale
		default:
			parts[i] = segment
		}
	}
	return "/" + strings.Join(parts, "/")
}

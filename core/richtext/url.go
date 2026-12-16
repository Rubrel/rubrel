package richtext

import (
	"regexp"
	"strings"
	"unicode"
)

// The rules of the editor's safeUrl (admin/src/editor/safe-url.ts): only web, mail and relative
// addresses, so a "javascript:" or "data:" value never becomes a live link. A path may not start with
// "//" or "/\": browsers read both as a link to another host.
var (
	allowed = regexp.MustCompile(`^(?i:https?://|mailto:|/(?:$|[^/\\])|#)`)
	// Browsers drop tabs and line breaks inside a URL.
	control = regexp.MustCompile(`[\x00-\x1f\x7f]`)
)

// SafeURL returns the address trimmed, and whether it may be linked to.
func SafeURL(value string) (string, bool) {
	url := strings.TrimFunc(value, isSpace)
	if !allowed.MatchString(url) || control.MatchString(url) {
		return "", false
	}
	return url, true
}

// isSpace is what JavaScript's trim and \s take as white space.
func isSpace(r rune) bool { return r != 0x85 && (unicode.IsSpace(r) || r == 0xfeff) }

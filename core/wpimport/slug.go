package wpimport

import (
	"net/url"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var ligatures = strings.NewReplacer("œ", "oe", "Œ", "oe", "æ", "ae", "Æ", "ae", "ß", "ss", "ø", "o", "Ø", "o", "đ", "d", "ł", "l", "Ł", "l")

// slugify makes the lower case slug Rubrel asks for (letters and digits, joined by single hyphens) from a
// WordPress slug, which may be percent-encoded, accented or in another script, or from a title. A name
// with no letter or digit of the Latin script gives "".
func slugify(s string) string {
	if decoded, err := url.PathUnescape(s); err == nil {
		s = decoded
	}
	var b strings.Builder
	hyphen := true // no hyphen first
	for _, r := range norm.NFD.String(ligatures.Replace(strings.ToLower(s))) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			hyphen = false
		case unicode.Is(unicode.Mn, r):
			// An accent stays with its letter, and is dropped.
		case !hyphen:
			b.WriteByte('-')
			hyphen = true
		}
	}
	out := strings.TrimRight(b.String(), "-")
	if len(out) > 120 {
		out = strings.TrimRight(out[:120], "-")
	}
	return out
}

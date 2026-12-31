package passwords

import (
	_ "embed"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	// MinLength is in characters.
	MinLength = 12
	maxBytes  = 1024
)

//go:embed common.txt
var commonList string

// common holds the most used passwords that are long enough to be chosen, in lower case.
var common = sync.OnceValue(func() map[string]bool {
	all := map[string]bool{}
	for line := range strings.Lines(commonList) {
		if line = strings.TrimSuffix(line, "\n"); !strings.HasPrefix(line, "#") {
			all[line] = true
		}
	}
	return all
})

// check refuses a new password that is too short, or that anyone would try first. It asks for no kind of
// character: that makes passwords hard to remember, not to guess (NIST SP 800-63B).
func check(password string) error {
	password = norm.NFC.String(password)
	switch {
	case !utf8.ValidString(password) || len(password) > maxBytes:
		return fmt.Errorf("%w: this password is too long, or is not text", ErrInvalid)
	case utf8.RuneCountInString(password) < MinLength:
		return fmt.Errorf("%w: a password has %d characters or more", ErrInvalid, MinLength)
	case common()[strings.ToLower(password)]:
		return fmt.Errorf("%w: this password is among the most used, and would be tried first", ErrInvalid)
	}
	return nil
}

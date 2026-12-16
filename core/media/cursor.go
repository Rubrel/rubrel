package media

import (
	"encoding/base64"
	"fmt"
	"strings"
	"time"
)

// A cursor names the last asset of a page by its place in the newest-first order: creation time, then
// ID. It grants nothing, so it needs no signature.

// Cursor returns the cursor of the page that follows a.
func Cursor(a Asset) string {
	return base64.RawURLEncoding.EncodeToString([]byte(a.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + a.ID))
}

// ParseCursor reads a cursor back.
func ParseCursor(s string) (created time.Time, id string, err error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	when, id, found := strings.Cut(string(raw), "|")
	if err == nil && found && id != "" {
		created, err = time.Parse(time.RFC3339Nano, when)
		if err == nil {
			return created, id, nil
		}
	}
	return time.Time{}, "", fmt.Errorf("%w: unreadable cursor", ErrInvalid)
}

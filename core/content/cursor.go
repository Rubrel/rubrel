package content

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Cursor is the position of the last entry of a page: its sort-key values and its ID, which breaks
// ties (ADR 0011). Values are strings: RFC 3339 timestamps or slugs, in the order of the sort keys.
type Cursor struct {
	Sort   []SortKey `json:"s"`
	Values []string  `json:"v"`
	ID     string    `json:"id"`
}

var errBadCursor = errors.New("bad cursor")

// cursorSigner signs cursors with HMAC-SHA-256, so a client can neither forge nor edit one.
type cursorSigner struct {
	key []byte
}

func newCursorSigner(key []byte) cursorSigner {
	if len(key) == 0 {
		// No configured key: cursors are valid for the life of the process only, and a restart makes
		// the clients that hold one start again from the first page (a 400 invalid_cursor).
		key = make([]byte, 32)
		_, _ = rand.Read(key) // crypto/rand.Read never fails (Go 1.24+)
	}
	return cursorSigner{key: slices.Clone(key)}
}

// encode returns the cursor that resumes after e in a list sorted by sort.
func (s cursorSigner) encode(sort []SortKey, e Entry) string {
	c := Cursor{Sort: sort, ID: e.ID}
	for _, key := range sort {
		c.Values = append(c.Values, sortValue(key.Field, e))
	}
	payload, _ := json.Marshal(c) // plain strings and booleans: cannot fail
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(s.sign(payload))
}

// decode checks the signature and that the cursor was made for the same sort order.
func (s cursorSigner) decode(raw string, sort []SortKey) (*Cursor, error) {
	encoded, signature, ok := strings.Cut(raw, ".")
	if !ok {
		return nil, errBadCursor
	}
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errBadCursor
	}
	mac, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || !hmac.Equal(mac, s.sign(payload)) {
		return nil, errBadCursor
	}
	var c Cursor
	if json.Unmarshal(payload, &c) != nil || !slices.Equal(c.Sort, sort) || len(c.Values) != len(sort) {
		return nil, errBadCursor
	}
	return &c, nil
}

func (s cursorSigner) sign(payload []byte) []byte {
	mac := hmac.New(sha256.New, s.key)
	mac.Write(payload)
	return mac.Sum(nil)
}

// sortValue returns the value of a sortable field, as the repository compares it: an RFC 3339 time, a
// slug, a position, the JSON text of an indexed data field ("null" when the entry has none), or nothing
// for the tree order, which the repository finds from the entry's ID.
func sortValue(field string, e Entry) string {
	switch field {
	case "created_at":
		return e.CreatedAt.UTC().Format(time.RFC3339Nano)
	case "updated_at":
		return e.UpdatedAt.UTC().Format(time.RFC3339Nano)
	case "slug":
		return e.Slug
	case positionKey:
		return strconv.Itoa(e.Position)
	case treeKey:
		return ""
	}
	return dataSortValue(field, e.Data)
}

// dataSortValue is the JSON text of a top-level value of the entry's data.
func dataSortValue(field string, data json.RawMessage) string {
	var object map[string]json.RawMessage
	_ = json.Unmarshal(data, &object) // stored data is a JSON object
	if value, ok := object[field]; ok {
		return string(bytes.TrimSpace(value))
	}
	return "null"
}

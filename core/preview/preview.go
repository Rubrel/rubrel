// Package preview signs and checks preview tokens (ADR 0041, rendering plan section 3). A token lets
// the device preview show one draft entry, at one revision, for a few minutes, without the session:
// the preview page is opened in a sandboxed iframe that has no cookies and no authority.
package preview

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

// DefaultTTL is how long a token lives: the preview refreshes with a new one after each edit.
const DefaultTTL = 5 * time.Minute

// Claims say what a token allows: one entry, as it was at one revision.
type Claims struct {
	Collection string `json:"c"`
	Entry      string `json:"e"`
	// Revision is the entry's updated-at time in Unix nanoseconds: an edit made after the token was
	// minted makes it stale, so a preview never shows something other than what was asked for.
	Revision int64 `json:"r"`
	// Expires is the end of the token's life, in Unix seconds.
	Expires int64 `json:"x"`
	// Hidden marks the fields whoever asked for the link may not read (ADR 0013): the preview page is
	// built without them. The token is readable, so it holds keyed digests and no name; ask Hides.
	Hidden []string `json:"h,omitempty"`
}

var (
	// ErrInvalid is any token that is malformed or not signed by this server. Callers answer 404, so
	// that nothing tells a guess from a wrong path.
	ErrInvalid = errors.New("invalid preview token")
	// ErrExpired is a genuine token past its life.
	ErrExpired = errors.New("expired preview token")
)

// Signer signs and verifies tokens with a key that is not the one of any other feature.
type Signer struct {
	key []byte
	ttl time.Duration
	now func() time.Time
}

// NewSigner derives the signing key from a server secret. An empty secret gives a random key: tokens
// then stop working when the server restarts, which a few-minute token survives.
func NewSigner(secret []byte, ttl time.Duration) *Signer {
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	if len(secret) == 0 {
		secret = []byte(rand.Text())
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("rubrel preview token v1"))
	return &Signer{key: mac.Sum(nil), ttl: ttl, now: time.Now}
}

// maxTokenLength bounds what Verify reads; a token longer than this is never honoured.
const maxTokenLength = 4096

// Sign returns a token for an entry revision, and when it expires. hidden are the fields the preview
// must leave out.
func (s *Signer) Sign(collection, entry string, revision time.Time, hidden ...string) (string, time.Time) {
	expires := s.now().Add(s.ttl)
	payload, _ := json.Marshal(Claims{Collection: collection, Entry: entry, Revision: revision.UnixNano(), Expires: expires.Unix(), Hidden: s.digests(entry, hidden)}) // plain fields always encode
	body := base64.RawURLEncoding.EncodeToString(payload)
	return body + "." + base64.RawURLEncoding.EncodeToString(s.mac(body)), expires
}

// Hides reports whether the preview the claims allow must leave a field out.
func (s *Signer) Hides(c Claims, field string) bool {
	return slices.Contains(c.Hidden, s.digest(c.Entry, field))
}

func (s *Signer) digests(entry string, fields []string) []string {
	var out []string
	for _, field := range fields {
		out = append(out, s.digest(entry, field))
	}
	return out
}

func (s *Signer) digest(entry, field string) string {
	return base64.RawURLEncoding.EncodeToString(s.mac("hidden\x00" + entry + "\x00" + field)[:12])
}

func (s *Signer) mac(body string) []byte {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(body))
	return m.Sum(nil)
}

// Verify checks the signature, then the expiry, and returns the claims.
func (s *Signer) Verify(token string) (Claims, error) {
	body, sig, ok := strings.Cut(token, ".")
	if !ok || len(token) > maxTokenLength {
		return Claims{}, ErrInvalid
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, s.mac(body)) {
		return Claims{}, ErrInvalid
	}
	payload, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return Claims{}, ErrInvalid
	}
	var c Claims
	if err := json.Unmarshal(payload, &c); err != nil || c.Collection == "" || c.Entry == "" {
		return Claims{}, ErrInvalid
	}
	if !s.now().Before(time.Unix(c.Expires, 0)) {
		return Claims{}, ErrExpired
	}
	return c, nil
}

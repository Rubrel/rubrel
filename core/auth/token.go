// Package auth authenticates API, MCP and agent callers with opaque tokens and turns them into a
// Principal, whose permissions are its owner's (core/permission) narrowed by the token (ADR 0013).
//
// A token is `rbl_<kind>_<random>`: 32 bytes from crypto/rand, base32-encoded. It is shown once, as a
// Secret; only its SHA-256 hash and a short display prefix are stored, and it is never logged.
//
// HTTP servers plug Authenticator in front of their handlers, then read the caller with PrincipalFrom
// or hand Authorizer() to the capability registry:
//
//	handler = auth.Authenticator{Tokens: tokens}.Wrap(mux)
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"fmt"
	"log/slog"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/capability"
)

// Kind is the kind of a token, part of its text so that a leaked token says what it opens.
type Kind string

const (
	// Personal tokens act for a user through the API and MCP. Expiry required, at most one year.
	Personal Kind = "pat"
	// Agent tokens act for one site agent (ADR 0016). Expiry required, at most one year.
	Agent Kind = "agt"
	// PublicRead tokens let headless front ends read published content.
	PublicRead Kind = "pub"
)

func (k Kind) valid() bool { return k == Personal || k == Agent || k == PublicRead }

const (
	// prefix is recognizable by gitleaks (harness/gitleaks.toml) and GitHub secret scanning.
	prefix      = "rbl_"
	randomBytes = 32
	// displayLength keeps `rbl_pat_` and four random characters: enough to tell tokens apart in a list,
	// far too little to guess the rest.
	displayLength = len(prefix + "pat_" + "abcd")
	maxLifetime   = 365 * 24 * time.Hour
	maxNameLength = 100
)

// encoding is lower-case base32 without padding: no character that needs escaping in a header or URL.
var encoding = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

var encodedLength = encoding.EncodedLen(randomBytes)

// Secret is a token in clear. It is only returned once, at creation; every way of printing, logging
// or encoding it shows "[redacted]" instead, so it cannot leak through a log line or a JSON response.
type Secret struct{ value string }

const redacted = "[redacted]"

// Reveal returns the token, to be shown to its owner once.
func (s Secret) Reveal() string { return s.value }

// Format implements fmt.Formatter for every verb, %#v and %x included.
func (Secret) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(redacted)) }

// LogValue implements slog.LogValuer.
func (Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

// MarshalText implements encoding.TextMarshaler, which JSON and XML encoders use.
func (Secret) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// newSecret draws a new token of kind k.
func newSecret(k Kind) Secret {
	b := make([]byte, randomBytes)
	_, _ = rand.Read(b) // crypto/rand.Read never fails (it crashes the program instead)
	return Secret{prefix + string(k) + "_" + encoding.EncodeToString(b)}
}

// parseSecret returns the kind of a well-formed token.
func parseSecret(raw string) (Kind, bool) {
	rest, ok := strings.CutPrefix(raw, prefix)
	if !ok {
		return "", false
	}
	kind, random, ok := strings.Cut(rest, "_")
	if !ok || !Kind(kind).valid() || len(random) != encodedLength {
		return "", false
	}
	_, err := encoding.DecodeString(random)
	return Kind(kind), err == nil
}

func hash(raw string) []byte {
	h := sha256.Sum256([]byte(raw))
	return h[:]
}

// Restrictions narrow what a token may do below its owner's permissions (ADR 0013). Empty lists do
// not restrict. Collections only restrict entries: a token limited to "articles" still reads assets.
type Restrictions struct {
	Collections []string            `json:"collections,omitempty"`
	Actions     []capability.Action `json:"actions,omitempty"`
	Networks    []netip.Prefix      `json:"networks,omitempty"`
}

// Token describes a token; it never holds the secret.
type Token struct {
	ID      string
	Kind    Kind
	OwnerID string
	Name    string
	// DisplayPrefix is the start of the token, such as rbl_pat_abcd, to recognize it in a list.
	DisplayPrefix string
	Restrictions  Restrictions
	// ExpiresAt is zero for a public read token that never expires.
	ExpiresAt  time.Time
	RevokedAt  time.Time
	LastUsedAt time.Time
	CreatedAt  time.Time
}

// unrestricted reports whether the token is a personal one that narrows nothing of its owner's
// permissions, so that a session opened with it acts as the owner (ADR 0052).
func (t Token) unrestricted() bool {
	r := t.Restrictions
	return t.Kind == Personal && len(r.Collections) == 0 && len(r.Actions) == 0 && len(r.Networks) == 0
}

// usableAt reports whether the token may authenticate at now, from address.
func (t Token) usableAt(now time.Time, from netip.Addr) bool {
	if !t.RevokedAt.IsZero() || (!t.ExpiresAt.IsZero() && !now.Before(t.ExpiresAt)) {
		return false
	}
	if len(t.Restrictions.Networks) == 0 {
		return true
	}
	for _, n := range t.Restrictions.Networks {
		if n.Contains(from) {
			return true
		}
	}
	return false
}

// permits reports whether the token's kind and restrictions let it use p; the owner's permissions are
// checked separately, on every request.
func (t Token) permits(p capability.Permission) bool {
	switch {
	case t.Kind == Agent && p.ForbiddenToTokens():
		return false
	case t.Kind == PublicRead && (p.Action != capability.Read || !publicResources[p.Resource]):
		return false
	case p.Resource == "entries" && len(t.Restrictions.Collections) > 0 && !slices.Contains(t.Restrictions.Collections, p.Qualifier):
		return false
	case len(t.Restrictions.Actions) > 0 && !slices.Contains(t.Restrictions.Actions, p.Action):
		return false
	}
	return true
}

// publicResources are the content a public read token may read; the service layer also limits it to
// published entries (Principal.PublishedOnly).
var publicResources = map[string]bool{"entries": true, "terms": true, "assets": true}

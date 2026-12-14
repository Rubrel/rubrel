package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/netip"
	"time"

	"github.com/rubrel/rubrel/core/audit"
)

// Admin sessions (ADR 0046): the user signs in with a personal API token, which is exchanged for a
// session secret held by the browser in a cookie. The token itself is never stored.

const (
	// SessionLifetime is how long a session lasts at most; it never outlives its token.
	SessionLifetime = 12 * time.Hour
	// SessionIdle is how long a session survives without a request.
	SessionIdle = 2 * time.Hour
	// sessionSeenEvery spares a write on each request: the last use is recorded at most this often.
	sessionSeenEvery = time.Minute
	sessionBytes     = 32
)

// ErrNoSession reports a session secret that opens nothing: unknown, signed out, expired, idle too
// long, or whose token no longer authenticates. The reasons are not told apart.
var ErrNoSession = errors.New("no session")

// RateLimitError reports too many failed sign-ins from a client.
type RateLimitError struct{ RetryAfter time.Duration }

func (e RateLimitError) Error() string { return "too many failed sign-ins" }

// SessionRecord is a stored session with its user and the token it was opened with.
type SessionRecord struct {
	LastSeenAt time.Time
	ExpiresAt  time.Time
	Email      string
	Name       string
	Credential Credential
}

// SessionStore persists sessions, keyed by the hash of their secret.
type SessionStore interface {
	// CreateSession stores a session of a token, forgets the expired ones and appends e.
	CreateSession(ctx context.Context, hash []byte, tokenID string, at, expiresAt time.Time, e audit.Event) error
	// Session returns the session with this hash, or ErrNotFound.
	Session(ctx context.Context, hash []byte) (SessionRecord, error)
	TouchSession(ctx context.Context, hash []byte, at time.Time) error
	DeleteSession(ctx context.Context, hash []byte, e audit.Event) error
	// Append records an event that changes nothing, such as a refused sign-in.
	Append(ctx context.Context, e audit.Event) error
}

// Session is an open session: who it acts for, and what the browser needs to keep using it.
type Session struct {
	Principal *Principal
	Email     string
	Name      string
	ExpiresAt time.Time
	// CSRF is the value a state-changing request must repeat in a header.
	CSRF string
}

// Sessions opens, resumes and closes admin sessions.
type Sessions struct {
	tokens   *Service
	store    SessionStore
	attempts *limiter
}

// NewSessions returns a session service on the tokens of s.
func NewSessions(s *Service, store SessionStore) *Sessions {
	return &Sessions{tokens: s, store: store, attempts: newLimiter()}
}

// SignIn exchanges a personal API token for a new session and returns the secret for the cookie. A
// refused token is ErrInvalidToken, whatever the reason; agent and public tokens are refused.
func (s *Sessions) SignIn(ctx context.Context, raw string, from netip.Addr) (string, Session, error) {
	now := s.tokens.now()
	if wait := s.attempts.take(from, now); wait > 0 {
		return "", Session{}, RateLimitError{RetryAfter: wait}
	}
	token, err := s.personalToken(ctx, raw, from)
	if err != nil {
		return "", Session{}, err
	}
	s.attempts.giveBack(from)
	random := make([]byte, sessionBytes)
	_, _ = rand.Read(random) // crypto/rand.Read never fails
	secret := base64.RawURLEncoding.EncodeToString(random)
	expires := now.Add(SessionLifetime)
	if !token.ExpiresAt.IsZero() && token.ExpiresAt.Before(expires) {
		expires = token.ExpiresAt
	}
	e := audit.New(ctx, audit.Actor{Kind: audit.User, ID: token.OwnerID}, "session.signIn", token.ID)
	e.Address = from
	if err := s.store.CreateSession(ctx, hash(secret), token.ID, now, expires, e); err != nil {
		return "", Session{}, err
	}
	session, err := s.Resume(ctx, secret, from)
	return secret, session, err
}

// personalToken authenticates the token presented at sign-in, and records a refusal. The rate limit
// comes first, so a flood of guesses cannot fill the append-only log.
func (s *Sessions) personalToken(ctx context.Context, raw string, from netip.Addr) (Token, error) {
	p, err := s.tokens.Authenticate(ctx, raw, from)
	actor := audit.Actor{Kind: audit.Anonymous}
	switch {
	case errors.Is(err, ErrInvalidToken):
	case err != nil:
		return Token{}, err
	default:
		token, _ := p.Token()
		if token.Kind == Personal {
			return token, nil
		}
		actor = audit.Actor{Kind: audit.Token, ID: token.ID}
	}
	e := audit.New(ctx, actor, "session.signInRefused", "")
	e.Address = from
	if err := s.store.Append(ctx, e); err != nil {
		return Token{}, err
	}
	return Token{}, ErrInvalidToken
}

// Resume returns the session a secret opens. The token behind it is checked again on every call:
// revoking it, disabling its owner or changing their roles takes effect on the next request.
func (s *Sessions) Resume(ctx context.Context, secret string, from netip.Addr) (Session, error) {
	key := hash(secret)
	r, err := s.store.Session(ctx, key)
	if errors.Is(err, ErrNotFound) {
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, err
	}
	now := s.tokens.now()
	c := r.Credential
	if !now.Before(r.ExpiresAt) || now.Sub(r.LastSeenAt) >= SessionIdle || c.OwnerDisabled || !c.usableAt(now, from) {
		return Session{}, ErrNoSession
	}
	owner, err := s.tokens.permissions.For(ctx, c.OwnerID)
	if err != nil {
		return Session{}, err
	}
	if now.Sub(r.LastSeenAt) >= sessionSeenEvery {
		if err := s.store.TouchSession(ctx, key, now); err != nil {
			return Session{}, err
		}
	}
	return Session{
		Principal: &Principal{userID: c.OwnerID, owner: owner, token: &c.Token, session: true},
		Email:     r.Email, Name: r.Name, ExpiresAt: r.ExpiresAt, CSRF: csrfToken(secret),
	}, nil
}

// SignOut closes the session of secret.
func (s *Sessions) SignOut(ctx context.Context, secret string, session Session) error {
	e := audit.New(ctx, session.Principal.AuditActor(), "session.signOut", "")
	return s.store.DeleteSession(ctx, hash(secret), e)
}

// csrfToken is derived from the session secret, so nothing more is stored and another site, which
// cannot read the cookie, cannot compute it.
func csrfToken(secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("rubrel-csrf"))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// ChecksCSRF reports whether header is the session's CSRF value, in constant time.
func (s Session) ChecksCSRF(header string) bool { return hmac.Equal([]byte(header), []byte(s.CSRF)) }

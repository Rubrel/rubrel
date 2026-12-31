package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/ratelimit"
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

// ReauthWindow is how recent a proof of identity must be for a sensitive action (ADR 0052).
const ReauthWindow = 10 * time.Minute

// MethodToken is how a session was opened.
const MethodToken = "token"

// CookieName names the session cookie; the __Host- prefix binds it to this origin, over https.
const CookieName = "__Host-rubrel_session"

// ErrReauth refuses a sensitive action until the caller proves who they are again.
var ErrReauth = errors.New("sign in again to do this")

// Cookie is the session cookie with this value, kept for maxAge seconds.
func Cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: CookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode}
}

// NewSession is a session to store, under the hash of its secret. It was opened with a token, a passkey, a
// password or an account at the single sign-on provider: one of the four identifiers says which.
type NewSession struct {
	Hash      []byte
	UserID    string
	TokenID   string
	PasskeyID string
	// PasswordID ends the session with the password that opened it (ADR 0097).
	PasswordID string
	// IdentityID ends the session with the link to the provider that opened it (ADR 0097).
	IdentityID string
	UserAgent  string
	Address    netip.Addr
	CreatedAt  time.Time
	ExpiresAt  time.Time
	// SecondFactorAt is when a second factor was given, zero without one.
	SecondFactorAt time.Time
	// ProvenAt is when the person proved who they are to the provider, zero for just now.
	ProvenAt time.Time
	// withCode says a code from an administrator, or a recovery code, came with the password.
	withCode bool
}

// SessionRecord is a stored session with its user and the token it was opened with. Without a token, its
// credential has no ID, only its owner.
type SessionRecord struct {
	ID                string
	ReauthenticatedAt time.Time
	LastSeenAt        time.Time
	ExpiresAt         time.Time
	Email             string
	Name              string
	Credential        Credential
	Factors           Factors
	// Proven says the session gave a second factor.
	Proven bool
	// OneFactor says it was opened with a password or at the provider: one factor, like a token.
	OneFactor bool
}

// SessionStore persists sessions, keyed by the hash of their secret.
type SessionStore interface {
	FactorStore
	// CreateSession stores a session, forgets the expired ones and appends e.
	CreateSession(ctx context.Context, s NewSession, e audit.Event) error
	// RedeemInvitation consumes the sign-in or recovery code with this hash, if it has not expired at now and its
	// account is a person who is not disabled, and stores t as a token of that account. It fills in the
	// actor and target of e. It returns ErrNotFound for any other code.
	RedeemInvitation(ctx context.Context, codeHash []byte, now time.Time, t Token, tokenHash []byte, e audit.Event) error
	// Reauthenticated records a fresh proof of identity on a session and appends e.
	Reauthenticated(ctx context.Context, sessionID string, at time.Time, e audit.Event) error
	// Session returns the session with this hash, or ErrNotFound: also for one opened with a password on a site
	// that no longer uses them.
	Session(ctx context.Context, hash []byte) (SessionRecord, error)
	TouchSession(ctx context.Context, hash []byte, at time.Time) error
	DeleteSession(ctx context.Context, hash []byte, e audit.Event) error
	// Append records an event that changes nothing, such as a refused sign-in.
	Append(ctx context.Context, e audit.Event) error
}

// Session is an open session: who it acts for, and what the browser needs to keep using it.
type Session struct {
	// ID names the session in the list of a user's sessions; it opens nothing.
	ID        string
	Principal *Principal
	// ReauthenticatedAt is the last proof of identity: signing in, or signing in again.
	ReauthenticatedAt time.Time
	Email             string
	Name              string
	ExpiresAt         time.Time
	// CSRF is the value a state-changing request must repeat in a header.
	CSRF string
	// TOTP says the account has an authenticator app: its codes, not its tokens, confirm its identity.
	TOTP bool
	// SecondFactorDue says the account needs a second factor and has none: the session only adds one
	// (ADR 0096). The server refuses it everything else.
	SecondFactorDue bool
}

// Sessions opens, resumes and closes admin sessions.
type Sessions struct {
	tokens   *Service
	store    SessionStore
	attempts attempts
	// offered says the server has a second factor to offer (OfferSecondFactor).
	offered bool
}

// NewSessions returns a session service on the tokens of s.
func NewSessions(s *Service, store SessionStore) *Sessions {
	sessions := &Sessions{tokens: s, store: store}
	sessions.attempts = attempts{ratelimit.NewMemory(func() time.Time { return sessions.tokens.now() })}
	return sessions
}

// ShareLimits counts sign-in attempts in a store several instances share, in place of the instance's own
// (ADR 0083). Call it before the server starts.
func (s *Sessions) ShareLimits(store ratelimit.Store) { s.attempts = attempts{store} }

// SignIn exchanges a personal API token for a new session and returns the secret for the cookie. A
// refused token is ErrInvalidToken, whatever the reason; agent and public tokens are refused. An account
// that must give a second factor gets a ChallengeError instead of a session.
func (s *Sessions) SignIn(ctx context.Context, raw string, from netip.Addr) (string, Session, error) {
	now := s.tokens.now()
	if wait := s.attempts.take(ctx, from); wait > 0 {
		return "", Session{}, RateLimitError{RetryAfter: wait}
	}
	token, err := s.personalToken(ctx, raw, from)
	if err != nil {
		return "", Session{}, err
	}
	s.attempts.giveBack(ctx, from)
	e := audit.New(ctx, audit.Actor{Kind: audit.User, ID: token.OwnerID}, "session.signIn", token.ID)
	return s.admit(ctx, tokenSession(token, now, from), e)
}

// tokenSession is the session a token opens: it never outlives it.
func tokenSession(token Token, now time.Time, from netip.Addr) NewSession {
	expires := now.Add(SessionLifetime)
	if !token.ExpiresAt.IsZero() && token.ExpiresAt.Before(expires) {
		expires = token.ExpiresAt
	}
	return NewSession{UserID: token.OwnerID, TokenID: token.ID, Address: from, CreatedAt: now, ExpiresAt: expires}
}

// OpenWithPasskey opens a session for a user whose passkey has just been verified (ADR 0052). The caller
// has checked the passkey and that the account is a person who is not disabled.
func (s *Sessions) OpenWithPasskey(ctx context.Context, userID, passkeyID string, from netip.Addr) (string, Session, error) {
	now := s.tokens.now()
	e := audit.New(ctx, audit.Actor{Kind: audit.User, ID: userID}, "session.signIn", passkeyID)
	return s.open(ctx, NewSession{UserID: userID, PasskeyID: passkeyID, Address: from, CreatedAt: now,
		ExpiresAt: now.Add(SessionLifetime)}, e)
}

// OpenWithPassword opens a session for a person whose password has just been verified (ADR 0097), under the
// same rules for the second factor as a token. withCode says that a code from an administrator, or a recovery
// code, came with it: without one, a password alone does not lead to adding a factor (ErrFactorFirst).
func (s *Sessions) OpenWithPassword(ctx context.Context, userID, passwordID string, from netip.Addr, withCode bool) (string, Session, error) {
	n := passwordSession(userID, passwordID, s.tokens.now(), from)
	n.withCode = withCode
	return s.admitOneFactor(ctx, n, "password")
}

func passwordSession(userID, passwordID string, now time.Time, from netip.Addr) NewSession {
	return NewSession{UserID: userID, PasswordID: passwordID, Address: from, CreatedAt: now, ExpiresAt: now.Add(SessionLifetime)}
}

// OpenWithIdentity opens a session for a person the single sign-on provider has just vouched for (ADR 0097),
// under the same rules for the second factor as a token. provenAt is when they last signed in there, zero when
// the provider does not say.
func (s *Sessions) OpenWithIdentity(ctx context.Context, userID, identityID string, from netip.Addr, provenAt time.Time) (string, Session, error) {
	n := identitySession(userID, identityID, s.tokens.now(), from)
	n.ProvenAt = provenAt
	return s.admitOneFactor(ctx, n, "sso")
}

// admitOneFactor admits a session opened with a password or at the provider, and says so in the log.
func (s *Sessions) admitOneFactor(ctx context.Context, n NewSession, method string) (string, Session, error) {
	e := audit.New(ctx, audit.Actor{Kind: audit.User, ID: n.UserID}, "session.signIn", n.PasswordID+n.IdentityID)
	e.Detail = json.RawMessage(`{"method":"` + method + `"}`)
	return s.admit(ctx, n, e)
}

func identitySession(userID, identityID string, now time.Time, from netip.Addr) NewSession {
	return NewSession{UserID: userID, IdentityID: identityID, Address: from, CreatedAt: now, ExpiresAt: now.Add(SessionLifetime)}
}

func (s *Sessions) open(ctx context.Context, n NewSession, e audit.Event) (string, Session, error) {
	secret := newHandle()
	n.Hash, n.UserAgent = hash(secret), userAgent(ctx)
	e.Address = n.Address
	if err := s.store.CreateSession(ctx, n, e); err != nil {
		return "", Session{}, err
	}
	session, err := s.Resume(ctx, secret, n.Address)
	return secret, session, err
}

// Attempt counts an attempt to prove an identity from a client against the sign-in limit; Succeeded
// gives it back.
func (s *Sessions) Attempt(ctx context.Context, from netip.Addr) error {
	if wait := s.attempts.take(ctx, from); wait > 0 {
		return RateLimitError{RetryAfter: wait}
	}
	return nil
}

// Succeeded forgets the attempt of a client that proved who it is.
func (s *Sessions) Succeeded(ctx context.Context, from netip.Addr) { s.attempts.giveBack(ctx, from) }

// Confirm records a fresh proof of identity on a session, given by a passkey.
func (s *Sessions) Confirm(ctx context.Context, session Session, from netip.Addr) error {
	e := audit.New(ctx, audit.Actor{Kind: audit.User, ID: session.Principal.UserID()}, "session.reauth", session.ID)
	e.Address = from
	return s.store.Reauthenticated(ctx, session.ID, s.tokens.now(), e)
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
	var token *Token // only for a session opened with one
	if c.ID != "" {
		token = &c.Token
	}
	if !now.Before(r.ExpiresAt) || now.Sub(r.LastSeenAt) >= SessionIdle || c.OwnerDisabled ||
		(token != nil && !c.usableAt(now, from)) {
		return Session{}, ErrNoSession
	}
	// A session from before the factor, or before the role asked for one, does not go on without it.
	unproven := (token != nil || r.OneFactor) && !r.Proven
	if unproven && s.asks(r.Factors) {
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
		ID: r.ID, ReauthenticatedAt: r.ReauthenticatedAt,
		Principal: &Principal{userID: c.OwnerID, owner: owner, token: token, session: true},
		Email:     r.Email, Name: r.Name, ExpiresAt: r.ExpiresAt, CSRF: csrfToken(secret),
		TOTP: r.Factors.TOTP, SecondFactorDue: unproven && s.requires(r.Factors),
	}, nil
}

// SignOut closes the session of secret.
func (s *Sessions) SignOut(ctx context.Context, secret string, session Session) error {
	e := audit.New(ctx, session.Principal.AuditActor(), "session.signOut", "")
	return s.store.DeleteSession(ctx, hash(secret), e)
}

// Fresh reports whether the last proof of identity is recent enough for a sensitive action.
func (s Sessions) Fresh(session Session) bool {
	return s.tokens.now().Sub(session.ReauthenticatedAt) < ReauthWindow
}

// Reauthenticate renews the proof of identity of a session with a full-access personal token of the
// same user (ADR 0052). Failures count against the sign-in rate limit and are audited. An account with an
// authenticator app gives a code of it instead (ReauthenticateWith): a token alone would be one factor.
func (s *Sessions) Reauthenticate(ctx context.Context, session Session, raw string, from netip.Addr) error {
	now := s.tokens.now()
	if wait := s.attempts.take(ctx, from); wait > 0 {
		return RateLimitError{RetryAfter: wait}
	}
	p, err := s.tokens.Authenticate(ctx, raw, from)
	if err != nil && !errors.Is(err, ErrInvalidToken) {
		return err
	}
	user := session.Principal.UserID()
	e := audit.New(ctx, audit.Actor{Kind: audit.User, ID: user}, "session.reauth", session.ID)
	e.Address = from
	if err != nil || session.TOTP || p.userID != user || !p.token.unrestricted() {
		e.Action = "session.reauthRefused"
		if err := s.store.Append(ctx, e); err != nil {
			return err
		}
		return ErrInvalidToken
	}
	s.attempts.giveBack(ctx, from)
	return s.store.Reauthenticated(ctx, session.ID, now, e)
}

type sessionKeyType struct{}

type userAgentKeyType struct{}

// WithSession returns ctx carrying the open session and its principal.
func WithSession(ctx context.Context, s Session) context.Context {
	return context.WithValue(WithPrincipal(ctx, s.Principal), sessionKeyType{}, s)
}

// SessionFrom returns the session of a request signed in with the admin's cookie.
func SessionFrom(ctx context.Context) (Session, bool) {
	s, ok := ctx.Value(sessionKeyType{}).(Session)
	return s, ok
}

// WithUserAgent returns ctx carrying the browser's name, which a new session keeps so that its user
// recognizes it.
func WithUserAgent(ctx context.Context, agent string) context.Context {
	return context.WithValue(ctx, userAgentKeyType{}, agent)
}

// maxUserAgent bounds what a client can make the server store.
const maxUserAgent = 200

func userAgent(ctx context.Context) string {
	s, _ := ctx.Value(userAgentKeyType{}).(string)
	if len(s) > maxUserAgent {
		s = s[:maxUserAgent]
	}
	return strings.ToValidUTF8(s, "")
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

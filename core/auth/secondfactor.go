package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/ratelimit"
)

// The second factor of a sign-in (F-USR-02, ADR 0096). A passkey is two factors by itself. Any other first
// factor goes through admit, which opens a session or answers with a challenge; whoever checks the
// second factor then opens the session with the challenge. core/auth/totp does it with authenticator apps
// and recovery codes.

const (
	// challengeLifetime is how long the second factor may take.
	challengeLifetime = 5 * time.Minute
	// ChallengeAttempts is how many codes one challenge takes.
	ChallengeAttempts = 5
	// An account takes few wrong codes, whatever the addresses they come from: guessing one of the three
	// codes valid at a time then succeeds about once in ten thousand days of trying.
	codeAttempts    = 5
	codeWindow      = 15 * time.Minute
	codeDayAttempts = 30
	codeDay         = 24 * time.Hour
	// A password is long and not a common one: more tries for whoever mistypes it, few enough to guess nothing.
	passwordAttempts    = 10
	passwordDayAttempts = 100
)

// ErrSecondFactor refuses a second factor or its challenge. The reasons are not told apart.
var ErrSecondFactor = errors.New("this code was not accepted")

// ErrFactorFirst refuses a password alone for an account that needs a second factor and has none: whoever
// guessed it would add their own (ADR 0097).
var ErrFactorFirst = errors.New("this account needs a second factor first")

// ChallengeError reports a first factor that was accepted and does not open a session alone: Challenge
// is the handle to give back with the second factor.
type ChallengeError struct{ Challenge string }

func (ChallengeError) Error() string { return "a second factor is needed" }

// Factors is what an account signs in with besides a token.
type Factors struct {
	// TOTP says an authenticator app was enrolled.
	TOTP bool
	// Passkey says the account has a passkey.
	Passkey bool
	// Required says a role of the account asks for a second factor.
	Required bool
}

// Challenge is a sign-in waiting for its second factor, stored under the hash of its handle.
type Challenge struct {
	Hash   []byte
	UserID string
	// The first factor that was accepted: one of the three.
	TokenID    string
	PasswordID string
	IdentityID string
	ExpiresAt  time.Time
}

// FactorStore persists what the second factor of a sign-in needs.
type FactorStore interface {
	Factors(ctx context.Context, userID string) (Factors, error)
	// SaveChallenge stores a challenge and forgets those expired at now.
	SaveChallenge(ctx context.Context, c Challenge, now time.Time) error
	// TryChallenge counts an attempt at the challenge with this hash and returns it. It returns ErrNotFound
	// when it is unknown, expired, or had limit attempts.
	TryChallenge(ctx context.Context, hash []byte, limit int, now time.Time) (Challenge, error)
	// CloseChallenge removes a challenge, or returns ErrNotFound when it is gone: it opens one session.
	CloseChallenge(ctx context.Context, hash []byte) error
}

// OfferSecondFactor turns the requirement of a second factor on. Call it, before the server starts, when
// the server has a way to give one: an account that needs a factor and has none may then only add one.
func (s *Sessions) OfferSecondFactor() { s.offered = true }

// admit opens the session of a first factor that was accepted, unless the account must give a second one.
// A factor that exists is always asked for, so that a stolen token cannot add one of its own; an account
// without any gets a session that can only add one (Session.SecondFactorDue).
func (s *Sessions) admit(ctx context.Context, n NewSession, e audit.Event) (string, Session, error) {
	f, err := s.store.Factors(ctx, n.UserID)
	if err != nil {
		return "", Session{}, err
	}
	if n.PasswordID != "" && !n.withCode && s.requires(f) && !f.TOTP && !f.Passkey {
		return "", Session{}, ErrFactorFirst
	}
	if !s.asks(f) {
		return s.open(ctx, n, e)
	}
	handle := newHandle()
	c := Challenge{Hash: hash(handle), UserID: n.UserID, TokenID: n.TokenID, PasswordID: n.PasswordID, IdentityID: n.IdentityID,
		ExpiresAt: n.CreatedAt.Add(challengeLifetime)}
	if err := s.store.SaveChallenge(ctx, c, n.CreatedAt); err != nil {
		return "", Session{}, err
	}
	return "", Session{}, ChallengeError{Challenge: handle}
}

// asks says whether an account gives a second factor when it does not sign in with a passkey.
func (s *Sessions) asks(f Factors) bool { return f.TOTP || (f.Passkey && s.requires(f)) }

// requires says whether an account may not go without a second factor. Where the server offers none, nobody
// could comply.
func (s *Sessions) requires(f Factors) bool { return f.Required && s.offered }

// RequiresSecondFactor says whether an account may not go without a second factor.
func (s *Sessions) RequiresSecondFactor(ctx context.Context, userID string) (bool, error) {
	f, err := s.store.Factors(ctx, userID)
	return s.requires(f), err
}

// CheckSecondFactor answers a challenge: check says whether the second factor is right for the account, and
// how it is called in the audit log. It opens the session and returns the secret for the cookie. A
// refusal is ErrSecondFactor, whatever the reason.
func (s *Sessions) CheckSecondFactor(ctx context.Context, handle string, from netip.Addr,
	check func(ctx context.Context, userID string) (string, error),
) (string, Session, error) {
	if err := s.Attempt(ctx, from); err != nil {
		return "", Session{}, err
	}
	c, err := s.store.TryChallenge(ctx, hash(handle), ChallengeAttempts, s.tokens.now())
	if errors.Is(err, ErrNotFound) {
		return "", Session{}, s.refuseFactor(ctx, audit.Actor{Kind: audit.Anonymous}, "session.secondFactorRefused", from)
	}
	if err != nil {
		return "", Session{}, err
	}
	user := audit.Actor{Kind: audit.User, ID: c.UserID}
	method, err := s.Guess(ctx, c.UserID, check)
	if errors.Is(err, ErrSecondFactor) {
		return "", Session{}, s.refuseFactor(ctx, user, "session.secondFactorRefused", from)
	}
	if err != nil {
		return "", Session{}, err
	}
	s.Succeeded(ctx, from)
	return s.openChallenged(ctx, c, method, from)
}

func (s *Sessions) openChallenged(ctx context.Context, c Challenge, method string, from netip.Addr) (string, Session, error) {
	now := s.tokens.now()
	n, detail, err := s.challenged(ctx, c, now, from)
	if err == nil {
		err = s.store.CloseChallenge(ctx, c.Hash)
	}
	if errors.Is(err, ErrNotFound) {
		return "", Session{}, ErrSecondFactor
	}
	if err != nil {
		return "", Session{}, err
	}
	n.SecondFactorAt = now
	detail["second_factor"] = method
	e := audit.New(ctx, audit.Actor{Kind: audit.User, ID: c.UserID}, "session.signIn", c.TokenID+c.PasswordID+c.IdentityID)
	e.Detail, _ = json.Marshal(detail) // strings always encode
	secret, session, err := s.open(ctx, n, e)
	if errors.Is(err, ErrNoSession) { // the token or the account was closed meanwhile
		err = ErrSecondFactor
	}
	return secret, session, err
}

// challenged is the session the first factor of a challenge opens, and what the audit log says of it. A
// challenge without a first factor opens nothing: its session would pass for one of a passkey.
func (s *Sessions) challenged(ctx context.Context, c Challenge, now time.Time, from netip.Addr) (NewSession, map[string]string, error) {
	switch {
	case c.TokenID != "":
		token, err := s.tokens.store.Token(ctx, c.TokenID)
		return tokenSession(token, now, from), map[string]string{}, err
	case c.PasswordID != "":
		return passwordSession(c.UserID, c.PasswordID, now, from), map[string]string{"method": "password"}, nil
	case c.IdentityID != "":
		return identitySession(c.UserID, c.IdentityID, now, from), map[string]string{"method": "sso"}, nil
	}
	return NewSession{}, nil, ErrNotFound
}

// Guess runs check for an account, within the few wrong codes an account takes. Only who gave the first
// factor, or holds the session, gets here, so that nobody else can use them up.
func (s *Sessions) Guess(ctx context.Context, userID string, check func(ctx context.Context, userID string) (string, error)) (string, error) {
	limit := accountLimit{store: s.attempts.store, key: "code", account: userID, attempts: codeAttempts, perDay: codeDayAttempts}
	if wait := limit.take(ctx); wait > 0 {
		return "", RateLimitError{RetryAfter: wait}
	}
	method, err := check(ctx, userID)
	if err == nil {
		limit.giveBack(ctx)
	}
	return method, err
}

// AttemptPassword counts a password tried for an email, from a client. The email is counted whether an account
// has it or not, so that the limit does not tell. PasswordAccepted gives the attempt back.
func (s *Sessions) AttemptPassword(ctx context.Context, email string, from netip.Addr) error {
	if err := s.Attempt(ctx, from); err != nil {
		return err
	}
	if wait := s.passwordLimit(email).take(ctx); wait > 0 {
		return RateLimitError{RetryAfter: wait}
	}
	return nil
}

// PasswordAccepted forgets the attempt of a right password.
func (s *Sessions) PasswordAccepted(ctx context.Context, email string, from netip.Addr) {
	s.passwordLimit(email).giveBack(ctx)
	s.Succeeded(ctx, from)
}

func (s *Sessions) passwordLimit(email string) accountLimit {
	// Hashed: the store may be shared, and an email may be long.
	account := hex.EncodeToString(hash(strings.ToLower(strings.TrimSpace(email))))
	return accountLimit{store: s.attempts.store, key: "password", account: account, attempts: passwordAttempts, perDay: passwordDayAttempts}
}

// accountLimit is how many wrong tries an account takes, in a short window and in a day.
type accountLimit struct {
	store            ratelimit.Store
	key, account     string
	attempts, perDay int
}

func (l accountLimit) keys() (short, day string) {
	return l.key + ":" + l.account, l.key + "-day:" + l.account
}

func (l accountLimit) take(ctx context.Context) time.Duration {
	short, day := l.keys()
	if wait, _ := l.store.Take(ctx, day, l.perDay, codeDay); wait > 0 {
		return wait
	}
	wait, _ := l.store.Take(ctx, short, l.attempts, codeWindow)
	if wait > 0 {
		_ = l.store.GiveBack(ctx, day) // refused before it was checked
	}
	return wait
}

func (l accountLimit) giveBack(ctx context.Context) {
	short, day := l.keys()
	_, _ = l.store.GiveBack(ctx, short), l.store.GiveBack(ctx, day)
}

func (s *Sessions) refuseFactor(ctx context.Context, actor audit.Actor, action string, from netip.Addr) error {
	e := audit.New(ctx, actor, action, "")
	e.Address = from
	return errors.Join(ErrSecondFactor, s.store.Append(ctx, e))
}

// ReauthenticateWith renews the proof of identity of a session with a second factor, which check verifies.
func (s *Sessions) ReauthenticateWith(ctx context.Context, session Session, from netip.Addr,
	check func(ctx context.Context, userID string) (string, error),
) error {
	if err := s.Attempt(ctx, from); err != nil {
		return err
	}
	user := session.Principal.UserID()
	_, err := s.Guess(ctx, user, check)
	if errors.Is(err, ErrSecondFactor) {
		return s.refuseFactor(ctx, audit.Actor{Kind: audit.User, ID: user}, "session.reauthRefused", from)
	}
	if err != nil {
		return err
	}
	s.Succeeded(ctx, from)
	return s.Confirm(ctx, session, from)
}

// Sensitive lets a person change their own credentials with full access and a fresh proof of identity, and
// records a refusal under the name of the action.
func (s *Sessions) Sensitive(ctx context.Context, by Session, action string) error {
	var reason string
	var err error
	switch {
	case !by.Principal.FullAccess():
		reason, err = "permission", fmt.Errorf("this session is restricted by its token: %w", permission.ErrForbidden)
	case !s.Fresh(by):
		reason, err = "reauthentication", ErrReauth
	default:
		return nil
	}
	e := audit.New(ctx, by.Principal.AuditActor(), action, by.Principal.UserID())
	e.Detail = json.RawMessage(`{"outcome":"refused","reason":"` + reason + `"}`)
	return errors.Join(err, s.store.Append(context.WithoutCancel(ctx), e))
}

// newHandle draws what names something in progress to the browser; the server keeps its hash.
func newHandle() string {
	random := make([]byte, sessionBytes)
	_, _ = rand.Read(random) // crypto/rand.Read never fails
	return base64.RawURLEncoding.EncodeToString(random)
}

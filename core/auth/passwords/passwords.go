// Package passwords signs people in with a password (F-USR-02, ADR 0097), where the site turned them on. A
// password is one factor: core/auth asks for the second one (ADR 0096). Here are the hash, what a password may
// be, and the refusals that say nothing about which accounts exist.
package passwords

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/netip"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
)

var (
	// ErrRefused refuses a sign-in. An unknown account, one without a password and a wrong password are not
	// told apart.
	ErrRefused = errors.New("this email and password were not accepted")
	// ErrOff reports that the site does not use passwords.
	ErrOff = errors.New("this site does not use passwords")
	// ErrInvalid reports a password that cannot be chosen.
	ErrInvalid = errors.New("invalid password")
)

// The actions of the audit log.
const (
	actionSet   = "accounts.passwordSet"
	actionReset = "accounts.passwordReset"
)

// Password is a stored password with its account.
type Password struct {
	ID     string
	UserID string
	Hash   string
}

// Store persists passwords. Writes append their audit event in the same transaction.
type Store interface {
	PasswordsOn(ctx context.Context) (bool, error)
	// PasswordOf returns the password of the person with this email, or auth.ErrNotFound without one, for an
	// agent and for a disabled account.
	PasswordOf(ctx context.Context, email string) (Password, error)
	// PasswordOfUser returns the password of an account, or auth.ErrNotFound.
	PasswordOfUser(ctx context.Context, userID string) (Password, error)
	// SetPassword replaces the password of an account and ends its sessions but keep.
	SetPassword(ctx context.Context, userID, hash, keep string, e audit.Event) error
	// Rehash stores the same password hashed with another cost.
	Rehash(ctx context.Context, id, hash string) error
	// ResetPassword consumes a sign-in or recovery code like auth.SessionStore.RedeemInvitation, replaces the
	// password of its account and ends its sessions. It returns auth.ErrNotFound for a code that does not work.
	ResetPassword(ctx context.Context, codeHash []byte, now time.Time, hash string, e audit.Event) (Password, error)
	Append(ctx context.Context, e audit.Event) error
}

// hashing is how many passwords are hashed at a time: each takes 32 MiB.
const hashing = 2

// Service signs in with passwords, and sets them.
type Service struct {
	store    Store
	sessions *auth.Sessions
	turns    chan struct{}
	// decoy is checked when there is no password to check, so that both take the same time.
	decoy string
	now   func() time.Time
}

// New returns the service.
func New(store Store, sessions *auth.Sessions) *Service {
	return &Service{store: store, sessions: sessions, turns: make(chan struct{}, hashing), decoy: hash(rand.Text()), now: time.Now}
}

func (s *Service) on(ctx context.Context) error {
	on, err := s.store.PasswordsOn(ctx)
	if err == nil && !on {
		return ErrOff
	}
	return err
}

// inTurn runs work, which hashes, when it is its turn.
func (s *Service) inTurn(ctx context.Context, work func()) error {
	select {
	case s.turns <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-s.turns }()
	work()
	return nil
}

// verify checks a password against the one stored, or a decoy when p is empty.
func (s *Service) verify(ctx context.Context, p Password, password string) (right, old bool, err error) {
	stored := p.Hash
	if stored != "" {
		if _, _, _, err := parse(stored); err != nil {
			slog.Error("a stored password cannot be checked", "user", p.UserID, "error", err)
			stored = ""
		}
	}
	known := stored != ""
	if !known {
		stored = s.decoy
	}
	if waited := s.inTurn(ctx, func() { right, old, err = matches(password, stored) }); waited != nil {
		return false, false, waited
	}
	return right && known, old, err
}

// SignIn opens a session with an email and a password, and returns the secret for the cookie. An account
// with a second factor gets an auth.ChallengeError instead.
func (s *Service) SignIn(ctx context.Context, email, password string, from netip.Addr) (string, auth.Session, error) {
	if err := s.on(ctx); err != nil {
		return "", auth.Session{}, err
	}
	if err := s.sessions.AttemptPassword(ctx, email, from); err != nil {
		return "", auth.Session{}, err
	}
	p, err := s.store.PasswordOf(ctx, email)
	if err != nil && !errors.Is(err, auth.ErrNotFound) {
		return "", auth.Session{}, err
	}
	right, old, err := s.verify(ctx, p, password)
	if err != nil {
		return "", auth.Session{}, err
	}
	if !right {
		return "", auth.Session{}, s.refuse(ctx, "session.passwordRefused", p.UserID, from, ErrRefused)
	}
	s.sessions.PasswordAccepted(ctx, email, from)
	if old {
		s.rehash(ctx, p, password)
	}
	secret, session, err := s.sessions.OpenWithPassword(ctx, p.UserID, p.ID, from, false)
	if errors.Is(err, auth.ErrFactorFirst) {
		err = s.refuse(ctx, "session.passwordRefused", p.UserID, from, err)
	}
	return secret, session, err
}

// rehash brings an old hash to today's cost. The sign-in goes on without it.
func (s *Service) rehash(ctx context.Context, p Password, password string) {
	var made string
	err := s.inTurn(ctx, func() { made = hash(password) })
	if err == nil {
		err = s.store.Rehash(ctx, p.ID, made)
	}
	if err != nil {
		slog.Warn("a password keeps its old hash", "user", p.UserID, "error", err)
	}
}

// refuse records a refusal, under the account when it is known: the log is for the administrators.
func (s *Service) refuse(ctx context.Context, action, userID string, from netip.Addr, err error) error {
	e := audit.New(ctx, audit.Actor{Kind: audit.Anonymous}, action, userID)
	e.Address = from
	return errors.Join(err, s.store.Append(ctx, e))
}

// Set chooses the password of the caller, with full access and a fresh proof of identity. Their other
// sessions end.
func (s *Service) Set(ctx context.Context, by auth.Session, password string) error {
	if err := s.on(ctx); err != nil {
		return err
	}
	if err := s.sessions.Sensitive(ctx, by, actionSet); err != nil {
		return err
	}
	if err := check(password); err != nil {
		return err
	}
	var made string
	if err := s.inTurn(ctx, func() { made = hash(password) }); err != nil {
		return err
	}
	user := by.Principal.UserID()
	return s.store.SetPassword(ctx, user, made, by.ID, audit.New(ctx, by.Principal.AuditActor(), actionSet, user))
}

// Reset chooses the password of the account a sign-in or recovery code was made for, and signs in. A code that
// does not work is auth.ErrInvalidToken, whatever the reason.
func (s *Service) Reset(ctx context.Context, code, password string, from netip.Addr) (string, auth.Session, error) {
	if err := s.on(ctx); err != nil {
		return "", auth.Session{}, err
	}
	// Before the code is used up.
	if err := check(password); err != nil {
		return "", auth.Session{}, err
	}
	if err := s.sessions.Attempt(ctx, from); err != nil {
		return "", auth.Session{}, err
	}
	stored, ok := auth.HashCode(code)
	if !ok {
		return "", auth.Session{}, s.refuse(ctx, "session.redeemRefused", "", from, auth.ErrInvalidToken)
	}
	var made string
	if err := s.inTurn(ctx, func() { made = hash(password) }); err != nil {
		return "", auth.Session{}, err
	}
	e := audit.New(ctx, audit.Actor{Kind: audit.User}, actionReset, "")
	e.Address = from
	p, err := s.store.ResetPassword(ctx, stored, s.now(), made, e)
	if errors.Is(err, auth.ErrNotFound) {
		return "", auth.Session{}, s.refuse(ctx, "session.redeemRefused", "", from, auth.ErrInvalidToken)
	}
	if err != nil {
		return "", auth.Session{}, err
	}
	s.sessions.Succeeded(ctx, from)
	return s.sessions.OpenWithPassword(ctx, p.UserID, p.ID, from, true)
}

// Reauthenticate renews the proof of identity of the caller's session with their password. An account with an
// authenticator app gives a code instead, as with a token.
func (s *Service) Reauthenticate(ctx context.Context, by auth.Session, password string, from netip.Addr) error {
	if err := s.on(ctx); err != nil {
		return err
	}
	return s.sessions.ReauthenticateWith(ctx, by, from, func(ctx context.Context, userID string) (string, error) {
		p, err := s.store.PasswordOfUser(ctx, userID)
		if err != nil && !errors.Is(err, auth.ErrNotFound) {
			return "", err
		}
		right, _, err := s.verify(ctx, p, password)
		if err == nil && (!right || by.TOTP) {
			err = auth.ErrSecondFactor
		}
		return "password", err
	})
}

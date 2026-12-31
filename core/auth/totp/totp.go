// Package totp is the second factor of the sign-ins that are not a passkey (F-USR-02, ADR 0096): codes of an
// authenticator app (RFC 6238), and the recovery codes that stand in for it. It checks codes and enrols apps;
// core/auth decides when a second factor is asked for, and opens the session.
package totp

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
)

const (
	secretBytes = 20 // the size of an HMAC-SHA-1 key (RFC 4226)
	// pendingLifetime is how long a new app may take to show its first code.
	pendingLifetime = 15 * time.Minute
)

// What a code can be, as the audit log names it.
const (
	authenticator = "authenticator"
	recoveryCode  = "recovery_code"
)

// The actions of the audit log.
const (
	actionAdd     = "accounts.secondFactorAdd"
	actionRefused = "accounts.secondFactorRefused"
	actionCodes   = "accounts.recoveryCodes"
)

// ErrInvalid reports a request that cannot be served as written.
var ErrInvalid = errors.New("invalid second factor request")

// App is the authenticator app of an account, its secrets sealed.
type App struct {
	Email string
	// Secret is empty until the app is confirmed.
	Secret []byte
	// Pending is the secret of an app being added, empty when there is none or it took too long.
	Pending []byte
}

// Store persists the apps and the recovery codes. Writes append their audit event in the same transaction.
type Store interface {
	// App returns the app of an account, empty when it has none, or auth.ErrNotFound without an account.
	App(ctx context.Context, userID string, now time.Time) (App, error)
	SavePending(ctx context.Context, userID string, sealed []byte, until time.Time) error
	// Confirm puts the pending app in use, if it is still the one sealed as given, with the step of the code
	// that proved it. It marks the session as having given a second factor and ends the sessions of the
	// account that did not. It stores codes when the account has no recovery codes, which it reports. It
	// returns auth.ErrNotFound when the pending app is another one.
	Confirm(ctx context.Context, userID, sessionID string, sealed []byte, step int64, codes [][]byte, e audit.Event) (bool, error)
	// UseStep records the step of an accepted code. It reports false for a step already used or older, so
	// that a code works once, even presented twice at the same moment.
	UseStep(ctx context.Context, userID string, step int64) (bool, error)
	// UseRecoveryCode removes a recovery code of an account, and reports whether it had it.
	UseRecoveryCode(ctx context.Context, userID string, hash []byte) (bool, error)
	// RenewRecoveryCodes replaces the recovery codes of an account.
	RenewRecoveryCodes(ctx context.Context, userID string, codes [][]byte, e audit.Event) error
	Factors(ctx context.Context, userID string) (auth.Factors, error)
	Append(ctx context.Context, e audit.Event) error
}

// Service checks codes and enrols apps.
type Service struct {
	store    Store
	sessions *auth.Sessions
	// sealer is nil without a key: no app can be added.
	sealer *Sealer
	issuer string
	now    func() time.Time
}

// New returns the service. The issuer is what the app shows beside the account: the name of the site.
// Without a sealer no app can be added, and the codes of those added before are refused.
func New(store Store, sessions *auth.Sessions, sealer *Sealer, issuer string) *Service {
	return &Service{store: store, sessions: sessions, sealer: sealer, issuer: issuer, now: time.Now}
}

// check verifies a second factor: a code of the app, or a recovery code, used up.
func (s *Service) check(code string) func(context.Context, string) (string, error) {
	return func(ctx context.Context, userID string) (string, error) {
		if hash, ok := auth.HashCode(code); ok {
			used, err := s.store.UseRecoveryCode(ctx, userID, hash)
			return accepted(recoveryCode, used, err)
		}
		app, err := s.store.App(ctx, userID, s.now())
		if err != nil {
			return "", err
		}
		step, err := s.stepOf(app.Secret, userID, code)
		if err != nil {
			return "", err
		}
		used, err := s.store.UseStep(ctx, userID, step)
		return accepted(authenticator, used, err)
	}
}

func accepted(method string, used bool, err error) (string, error) {
	switch {
	case err != nil:
		return "", err
	case !used:
		return "", auth.ErrSecondFactor
	}
	return method, nil
}

// stepOf returns the time step of a code of a sealed secret. A secret that no longer opens refuses every
// code: the operator finds why in the log, the person has their recovery codes.
func (s *Service) stepOf(sealed []byte, userID, code string) (int64, error) {
	if code = clean(code); code == "" || len(sealed) == 0 {
		return 0, auth.ErrSecondFactor
	}
	secret, err := s.sealer.open(sealed, userID)
	if err != nil {
		slog.Error("a code of an authenticator app cannot be checked", "user", userID, "error", err)
		return 0, auth.ErrSecondFactor
	}
	step, ok := match(secret, code, s.now())
	if !ok {
		return 0, auth.ErrSecondFactor
	}
	return step, nil
}

// SignIn answers a challenge with a code and opens the session, returning the secret for the cookie.
func (s *Service) SignIn(ctx context.Context, challenge, code string, from netip.Addr) (string, auth.Session, error) {
	return s.sessions.CheckSecondFactor(ctx, challenge, from, s.check(code))
}

// Reauthenticate renews the proof of identity of the caller's session with a code.
func (s *Service) Reauthenticate(ctx context.Context, by auth.Session, code string, from netip.Addr) error {
	return s.sessions.ReauthenticateWith(ctx, by, from, s.check(code))
}

var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// Enrolment is what a new app needs, shown once.
type Enrolment struct {
	// Secret is typed in the app when its camera cannot read URI as a QR code.
	Secret string
	URI    string
}

// Begin draws the secret of a new app for the caller. The app in use, if any, keeps working until a code
// of the new one is typed.
func (s *Service) Begin(ctx context.Context, by auth.Session) (Enrolment, error) {
	if err := s.sessions.Sensitive(ctx, by, actionAdd); err != nil {
		return Enrolment{}, err
	}
	if s.sealer == nil {
		return Enrolment{}, fmt.Errorf("%w: this server has no key to protect the secrets of authenticator apps (%s)", ErrInvalid, KeyEnv)
	}
	user, now := by.Principal.UserID(), s.now()
	app, err := s.store.App(ctx, user, now)
	if err != nil {
		return Enrolment{}, err
	}
	secret := make([]byte, secretBytes)
	_, _ = rand.Read(secret) // crypto/rand.Read never fails
	if err := s.store.SavePending(ctx, user, s.sealer.seal(secret, user), now.Add(pendingLifetime)); err != nil {
		return Enrolment{}, err
	}
	text := encoding.EncodeToString(secret)
	return Enrolment{Secret: text, URI: s.uri(app.Email, text)}, nil
}

// uri is what the QR code holds, in the format the apps share. They read %20, not +, as a space.
func (s *Service) uri(email, secret string) string {
	q := url.Values{"secret": {secret}, "issuer": {s.issuer}, "algorithm": {"SHA1"},
		"digits": {strconv.Itoa(digits)}, "period": {strconv.Itoa(period)}}
	return "otpauth://totp/" + url.PathEscape(s.issuer) + ":" + url.PathEscape(email) + "?" + strings.ReplaceAll(q.Encode(), "+", "%20")
}

// Confirm puts the new app in use once it shows a right code. The first factor of an account comes with
// recovery codes, returned once.
func (s *Service) Confirm(ctx context.Context, by auth.Session, code string, from netip.Addr) ([]string, error) {
	if err := s.sessions.Sensitive(ctx, by, actionAdd); err != nil {
		return nil, err
	}
	var codes []string
	_, err := s.sessions.Guess(ctx, by.Principal.UserID(), func(ctx context.Context, user string) (string, error) {
		app, err := s.store.App(ctx, user, s.now())
		if err != nil {
			return "", err
		}
		step, err := s.stepOf(app.Pending, user, code)
		if err != nil {
			return "", err
		}
		made, hashes := auth.NewRecoveryCodes()
		first, err := s.store.Confirm(ctx, user, by.ID, app.Pending, step, hashes, audit.New(ctx, by.Principal.AuditActor(), actionAdd, user))
		if errors.Is(err, auth.ErrNotFound) {
			return "", auth.ErrSecondFactor
		}
		if first {
			codes = made
		}
		return authenticator, err
	})
	if errors.Is(err, auth.ErrSecondFactor) {
		e := audit.New(ctx, by.Principal.AuditActor(), actionRefused, by.Principal.UserID())
		e.Address = from
		return nil, errors.Join(err, s.store.Append(ctx, e))
	}
	return codes, err
}

// NewRecoveryCodes replaces the caller's recovery codes and returns them once. They stand in for a passkey
// or an authenticator app, and go with the last one.
func (s *Service) NewRecoveryCodes(ctx context.Context, by auth.Session) ([]string, error) {
	if err := s.sessions.Sensitive(ctx, by, actionCodes); err != nil {
		return nil, err
	}
	user := by.Principal.UserID()
	f, err := s.store.Factors(ctx, user)
	if err != nil {
		return nil, err
	}
	if !f.TOTP && !f.Passkey {
		return nil, fmt.Errorf("%w: add a passkey or an authenticator app first", ErrInvalid)
	}
	codes, hashes := auth.NewRecoveryCodes()
	return codes, s.store.RenewRecoveryCodes(ctx, user, hashes, audit.New(ctx, by.Principal.AuditActor(), actionCodes, user))
}

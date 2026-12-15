// Package passkeys signs people in with WebAuthn and gives them recovery codes (ADR 0052). The
// cryptography is github.com/go-webauthn/webauthn; here are the rules: who may add a passkey, single-use
// challenges, user verification, and the rate limit of signing in.
package passkeys

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/permission"
)

const (
	// ceremonyLifetime is how long a challenge may be answered.
	ceremonyLifetime = 5 * time.Minute
	// recoveryCodes is how many codes an account gets.
	recoveryCodes = 10
	maxName       = 100
)

// The purposes of a ceremony: an answer given to one does not serve another.
const (
	register = "register"
	signIn   = "signin"
	reauth   = "reauth"
)

var (
	// ErrRefused refuses a passkey or a challenge. The reasons are not told apart.
	ErrRefused = errors.New("this passkey was not accepted")
	// ErrInvalid reports a request that cannot be served as written.
	ErrInvalid = errors.New("invalid passkey request")
)

// Passkey is a stored WebAuthn credential: a public key and counters, no secret.
type Passkey struct {
	ID           string
	UserID       string
	Name         string
	CredentialID []byte
	Credential   []byte
}

// User is an account as a ceremony sees it.
type User struct {
	ID       string
	Email    string
	Name     string
	Disabled bool
	Agent    bool
	Passkeys []Passkey
}

// Ceremony is a challenge in progress, stored under the hash of its handle.
type Ceremony struct {
	Hash      []byte
	UserID    string // empty when signing in: the passkey says who it is
	Purpose   string
	Data      []byte
	ExpiresAt time.Time
}

// Store persists passkeys, challenges and recovery codes. Writes append their audit event in the same
// transaction.
type Store interface {
	// PasskeyUser returns an account with its passkeys, or permission.ErrNotFound.
	PasskeyUser(ctx context.Context, id string) (User, error)
	// SaveCeremony stores a challenge and forgets those expired at now.
	SaveCeremony(ctx context.Context, c Ceremony, now time.Time) error
	// TakeCeremony removes and returns the challenge with this hash and purpose, or permission.ErrNotFound.
	TakeCeremony(ctx context.Context, hash []byte, purpose string, now time.Time) (Ceremony, error)
	// AddPasskey stores a passkey, and codes as the recovery codes of an account that has none, which it
	// reports. It returns permission.ErrConflict for a credential already stored.
	AddPasskey(ctx context.Context, p Passkey, codes [][]byte, e audit.Event) (bool, error)
	// UsePasskey records a use, with the credential's new counters.
	UsePasskey(ctx context.Context, id string, credential []byte, at time.Time) error
	// RenewRecoveryCodes replaces the recovery codes of an account.
	RenewRecoveryCodes(ctx context.Context, userID string, codes [][]byte, e audit.Event) error
	Append(ctx context.Context, e audit.Event) error
}

// Service runs the ceremonies.
type Service struct {
	web      *webauthn.WebAuthn
	store    Store
	sessions *auth.Sessions
	now      func() time.Time
}

// New returns the service for the site served at origin, such as https://cms.example.org. The origin
// comes from the configuration, never from a request: passkeys are bound to it. Browsers allow them
// over https, and over http on localhost.
func New(origin string, store Store, sessions *auth.Sessions) (*Service, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil ||
		(u.Scheme != "https" && (u.Scheme != "http" || u.Hostname() != "localhost")) {
		return nil, fmt.Errorf("%w: the origin is https://host, or http://localhost with its port, not %q", ErrInvalid, origin)
	}
	limit := webauthn.TimeoutConfig{Enforce: true, Timeout: ceremonyLifetime, TimeoutUVD: ceremonyLifetime}
	web, err := webauthn.New(&webauthn.Config{
		RPID: u.Hostname(), RPDisplayName: "Rubrel", RPOrigins: []string{origin},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{Login: limit, Registration: limit},
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return &Service{web: web, store: store, sessions: sessions, now: time.Now}, nil
}

// account adapts a User to the library.
type account struct {
	User
	credentials []webauthn.Credential
}

func (a account) WebAuthnID() []byte                         { return []byte(a.ID) }
func (a account) WebAuthnName() string                       { return a.Email }
func (a account) WebAuthnDisplayName() string                { return a.Name }
func (a account) WebAuthnCredentials() []webauthn.Credential { return a.credentials }

// account loads a person who may sign in.
func (s *Service) account(ctx context.Context, id string) (account, error) {
	u, err := s.store.PasskeyUser(ctx, id)
	if errors.Is(err, permission.ErrNotFound) || (err == nil && (u.Disabled || u.Agent)) {
		return account{}, ErrRefused
	}
	if err != nil {
		return account{}, err
	}
	a := account{User: u, credentials: make([]webauthn.Credential, len(u.Passkeys))}
	for i, p := range u.Passkeys {
		if err := json.Unmarshal(p.Credential, &a.credentials[i]); err != nil {
			return account{}, fmt.Errorf("stored passkey %s: %w", p.ID, err)
		}
	}
	return a, nil
}

// keep stores a challenge and returns the handle that answers it.
func (s *Service) keep(ctx context.Context, purpose, userID string, data *webauthn.SessionData) (string, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	random := make([]byte, sha256.Size)
	_, _ = rand.Read(random) // crypto/rand.Read never fails
	handle := base64.RawURLEncoding.EncodeToString(random)
	now := s.now()
	c := Ceremony{Hash: hashOf(handle), UserID: userID, Purpose: purpose, Data: raw, ExpiresAt: now.Add(ceremonyLifetime)}
	return handle, s.store.SaveCeremony(ctx, c, now)
}

// take consumes a challenge: it is answered once. One begun for another account is refused.
func (s *Service) take(ctx context.Context, purpose, userID, handle string) (webauthn.SessionData, error) {
	var data webauthn.SessionData
	c, err := s.store.TakeCeremony(ctx, hashOf(handle), purpose, s.now())
	if errors.Is(err, permission.ErrNotFound) || (err == nil && c.UserID != userID) {
		return data, ErrRefused
	}
	if err != nil {
		return data, err
	}
	return data, json.Unmarshal(c.Data, &data)
}

func hashOf(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// sensitive lets a change of one's credentials through with full access and a fresh proof of identity,
// and records a refusal.
func (s *Service) sensitive(ctx context.Context, by auth.Session, action string) error {
	var reason string
	var err error
	switch {
	case !by.Principal.FullAccess():
		reason, err = "permission", fmt.Errorf("this session is restricted by its token: %w", permission.ErrForbidden)
	case !s.sessions.Fresh(by):
		reason, err = "reauthentication", auth.ErrReauth
	default:
		return nil
	}
	e := audit.New(ctx, by.Principal.AuditActor(), action, by.Principal.UserID())
	e.Detail = json.RawMessage(`{"outcome":"refused","reason":"` + reason + `"}`)
	if lost := s.store.Append(context.WithoutCancel(ctx), e); lost != nil {
		return errors.Join(err, lost)
	}
	return err
}

// BeginRegistration starts adding a passkey to the caller's account.
func (s *Service) BeginRegistration(ctx context.Context, by auth.Session) (string, any, error) {
	if err := s.sensitive(ctx, by, "passkeys.add"); err != nil {
		return "", nil, err
	}
	a, err := s.account(ctx, by.Principal.UserID())
	if err != nil {
		return "", nil, err
	}
	options, data, err := s.web.BeginRegistration(a,
		webauthn.WithExclusions(webauthn.Credentials(a.credentials).CredentialDescriptors()))
	if err != nil {
		return "", nil, err
	}
	handle, err := s.keep(ctx, register, a.ID, data)
	return handle, options.Response, err
}

// Register stores the passkey the browser made. The first one comes with recovery codes, returned once.
func (s *Service) Register(ctx context.Context, by auth.Session, handle, name string, response []byte) ([]string, error) {
	if err := s.sensitive(ctx, by, "passkeys.add"); err != nil {
		return nil, err
	}
	if name = strings.TrimSpace(name); name == "" || utf8.RuneCountInString(name) > maxName {
		return nil, fmt.Errorf("%w: a passkey has a name of at most %d characters", ErrInvalid, maxName)
	}
	a, err := s.account(ctx, by.Principal.UserID())
	if err != nil {
		return nil, err
	}
	data, err := s.take(ctx, register, a.ID, handle)
	if err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return nil, ErrRefused
	}
	credential, err := s.web.CreateCredential(a, data, parsed)
	if err != nil {
		return nil, ErrRefused
	}
	raw, err := json.Marshal(credential)
	if err != nil {
		return nil, err
	}
	codes, hashes := newCodes()
	p := Passkey{UserID: a.ID, Name: name, CredentialID: credential.ID, Credential: raw}
	first, err := s.store.AddPasskey(ctx, p, hashes, audit.New(ctx, by.Principal.AuditActor(), "passkeys.add", a.ID))
	if err != nil || !first {
		return nil, err
	}
	return codes, nil
}

// NewRecoveryCodes replaces the caller's recovery codes and returns them once.
func (s *Service) NewRecoveryCodes(ctx context.Context, by auth.Session) ([]string, error) {
	if err := s.sensitive(ctx, by, "passkeys.codes"); err != nil {
		return nil, err
	}
	a, err := s.account(ctx, by.Principal.UserID())
	if err != nil {
		return nil, err
	}
	// Recovery codes stand in for passkeys and go with the last one.
	if len(a.Passkeys) == 0 {
		return nil, fmt.Errorf("%w: add a passkey first", ErrInvalid)
	}
	codes, hashes := newCodes()
	e := audit.New(ctx, by.Principal.AuditActor(), "passkeys.codes", a.ID)
	if err := s.store.RenewRecoveryCodes(ctx, a.ID, hashes, e); err != nil {
		return nil, err
	}
	return codes, nil
}

// newCodes draws recovery codes. They are redeemed like sign-in codes (auth.Sessions.Redeem).
func newCodes() (codes []string, hashes [][]byte) {
	for range recoveryCodes {
		code, hash := auth.NewInviteCode()
		codes, hashes = append(codes, code.Reveal()), append(hashes, hash)
	}
	return codes, hashes
}

// BeginSignIn starts a sign-in: the browser offers the passkeys it holds for this site. It counts as
// an attempt until the answer is accepted.
func (s *Service) BeginSignIn(ctx context.Context, from netip.Addr) (string, any, error) {
	if err := s.sessions.Attempt(ctx, from); err != nil {
		return "", nil, err
	}
	options, data, err := s.web.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return "", nil, err
	}
	handle, err := s.keep(ctx, signIn, "", data)
	return handle, options.Response, err
}

// SignIn verifies the answer and opens a session, returning the secret for the cookie.
func (s *Service) SignIn(ctx context.Context, handle string, response []byte, from netip.Addr) (string, auth.Session, error) {
	data, err := s.take(ctx, signIn, "", handle)
	if err != nil {
		return "", auth.Session{}, s.refused(ctx, "session.signInRefused", "", from, err)
	}
	var found account
	id, err := s.verify(ctx, response, func(parsed *protocol.ParsedCredentialAssertionData) (*webauthn.Credential, error) {
		find := func(_, userHandle []byte) (webauthn.User, error) {
			found, err = s.account(ctx, string(userHandle))
			return found, err
		}
		_, credential, err := s.web.ValidatePasskeyLogin(find, data, parsed)
		return credential, err
	}, func() []Passkey { return found.Passkeys })
	if err != nil {
		return "", auth.Session{}, s.refused(ctx, "session.signInRefused", "", from, err)
	}
	s.sessions.Succeeded(ctx, from)
	return s.sessions.OpenWithPasskey(ctx, found.ID, id, from)
}

// BeginReauth asks the caller for one of their passkeys again.
func (s *Service) BeginReauth(ctx context.Context, by auth.Session) (string, any, error) {
	a, err := s.account(ctx, by.Principal.UserID())
	if err != nil {
		return "", nil, err
	}
	options, data, err := s.web.BeginLogin(a, webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return "", nil, ErrRefused // the account has no passkey
	}
	handle, err := s.keep(ctx, reauth, a.ID, data)
	return handle, options.Response, err
}

// Reauthenticate renews the proof of identity of the caller's session.
func (s *Service) Reauthenticate(ctx context.Context, by auth.Session, handle string, response []byte, from netip.Addr) error {
	if err := s.sessions.Attempt(ctx, from); err != nil {
		return err
	}
	a, err := s.account(ctx, by.Principal.UserID())
	if err != nil {
		return err
	}
	data, err := s.take(ctx, reauth, a.ID, handle)
	if err == nil {
		_, err = s.verify(ctx, response, func(parsed *protocol.ParsedCredentialAssertionData) (*webauthn.Credential, error) {
			return s.web.ValidateLogin(a, data, parsed)
		}, func() []Passkey { return a.Passkeys })
	}
	if err != nil {
		return s.refused(ctx, "session.reauthRefused", a.ID, from, err)
	}
	s.sessions.Succeeded(ctx, from)
	return s.sessions.Confirm(ctx, by, from)
}

// verify checks an assertion and records the use of its passkey, whose ID it returns. A counter going
// backwards, the sign of a copied authenticator, is refused.
func (s *Service) verify(ctx context.Context, response []byte,
	validate func(*protocol.ParsedCredentialAssertionData) (*webauthn.Credential, error), stored func() []Passkey,
) (string, error) {
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return "", ErrRefused
	}
	credential, err := validate(parsed)
	if err != nil || credential.Authenticator.CloneWarning {
		return "", ErrRefused
	}
	raw, err := json.Marshal(credential)
	if err != nil {
		return "", err
	}
	for _, p := range stored() {
		if string(p.CredentialID) == string(credential.ID) {
			return p.ID, s.store.UsePasskey(ctx, p.ID, raw, s.now())
		}
	}
	return "", ErrRefused
}

// refused records a refusal; another failure is returned as it is.
func (s *Service) refused(ctx context.Context, action, userID string, from netip.Addr, err error) error {
	if !errors.Is(err, ErrRefused) {
		return err
	}
	actor := audit.Actor{Kind: audit.Anonymous}
	if userID != "" {
		actor = audit.Actor{Kind: audit.User, ID: userID}
	}
	e := audit.New(ctx, actor, action, "")
	e.Address = from
	if lost := s.store.Append(ctx, e); lost != nil {
		return errors.Join(err, lost)
	}
	return err
}

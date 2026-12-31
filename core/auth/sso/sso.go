// Package sso signs people in with an OpenID Connect provider (F-USR-02, ADR 0097), when the operator names
// one. The protocol is github.com/coreos/go-oidc and golang.org/x/oauth2; here are the rules: requests used
// once and bound to a browser, accounts found by issuer and subject and never by email, and the roles a claim
// gives. What the provider says is one factor: core/auth asks for the second one (ADR 0096).
package sso

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/oauth2"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/permission"
)

// requestLifetime is how long signing in at the provider may take.
const requestLifetime = 10 * time.Minute

// The state sent to the provider starts with what the answer is for: the admin reads it to know which route
// to call. The request stored under it says the same.
const (
	signInPrefix = "in."
	linkPrefix   = "link."
)

var (
	// ErrRefused refuses an answer of the provider. The log says why.
	ErrRefused = errors.New("this sign-in was not accepted")
	// ErrUnknown refuses a person whom no account of the site is linked to, or whose account is disabled.
	ErrUnknown = errors.New("no account is linked to this one")
	// ErrNoRole refuses to create an account that would have no role.
	ErrNoRole = errors.New("the provider gives this person no role")
	// ErrEmail refuses to create an account without a verified email.
	ErrEmail = errors.New("the provider gives no verified email")
	// ErrEmailTaken refuses to create an account whose email another one has.
	ErrEmailTaken = errors.New("an account has this email")
	// ErrTaken refuses to link an account that is already linked.
	ErrTaken = errors.New("already linked")
)

// Request is a person sent to the provider, stored under the hash of the state and the handle.
type Request struct {
	Hash []byte
	// UserID is who links their account, empty when signing in.
	UserID    string
	Nonce     string
	Verifier  string
	ExpiresAt time.Time
}

// Identity links an account of the site to one of the provider.
type Identity struct {
	ID       string
	UserID   string
	Disabled bool
}

// NewIdentity is an identity to store.
type NewIdentity struct {
	UserID  string
	Issuer  string
	Subject string
	Email   string
}

// Store persists requests and identities. Writes append their audit event in the same transaction.
type Store interface {
	// SaveSSORequest stores a request and forgets those expired at now.
	SaveSSORequest(ctx context.Context, r Request, now time.Time) error
	// TakeSSORequest removes and returns the request with this hash, or permission.ErrNotFound.
	TakeSSORequest(ctx context.Context, hash []byte, now time.Time) (Request, error)
	// UseIdentity returns the identity and records its use with the email the provider gives now, or returns
	// permission.ErrNotFound.
	UseIdentity(ctx context.Context, issuer, subject, email string, at time.Time) (Identity, error)
	// LinkIdentity adds an identity to an account. It returns permission.ErrConflict when either is linked.
	LinkIdentity(ctx context.Context, n NewIdentity, e audit.Event) error
	// CreateLinked creates an account with these roles and its identity. It returns permission.ErrConflict when
	// an account has the email, and permission.ErrInvalid when none of the roles exists for people.
	CreateLinked(ctx context.Context, n NewIdentity, name string, roles []string, e audit.Event) (Identity, error)
	// SetManagedRoles gives an account, among the managed roles, the given ones and no other; its other roles
	// stay. e is recorded only when something changes. It returns permission.ErrLastAdmin rather than take the
	// last technical administrator away.
	SetManagedRoles(ctx context.Context, userID string, managed, given []string, e audit.Event) error
	Append(ctx context.Context, e audit.Event) error
}

// Service signs in with the provider and links accounts to it.
type Service struct {
	config   *Config
	provider *provider
	store    Store
	sessions *auth.Sessions
	now      func() time.Time
}

// New returns the service. client is the guard's (outbound.SignIn).
func New(config *Config, client *outbound.Client, store Store, sessions *auth.Sessions) *Service {
	s := &Service{config: config, store: store, sessions: sessions, now: time.Now}
	s.provider = &provider{config: config, client: client, now: func() time.Time { return s.now() }}
	return s
}

// Departure is where to send the browser, and what it keeps until it is back. The state travels through the
// provider and the handle does not, so that an answer only serves the browser that asked.
type Departure struct {
	URL    string `json:"url"`
	Handle string `json:"handle"`
}

// Depart prepares a sign-in.
func (s *Service) Depart(ctx context.Context) (Departure, error) {
	return s.depart(ctx, signInPrefix, "")
}

// DepartToLink prepares the linking of the caller's account, with a fresh proof of identity.
func (s *Service) DepartToLink(ctx context.Context, by auth.Session) (Departure, error) {
	if err := s.sessions.Sensitive(ctx, by, "accounts.ssoLink"); err != nil {
		return Departure{}, err
	}
	return s.depart(ctx, linkPrefix, by.Principal.UserID())
}

func (s *Service) depart(ctx context.Context, prefix, userID string) (Departure, error) {
	d, err := s.provider.describe(ctx)
	if err != nil {
		return Departure{}, err
	}
	state, handle, now := prefix+rand.Text(), rand.Text(), s.now()
	r := Request{Hash: key(state, handle), UserID: userID, Nonce: rand.Text(), Verifier: oauth2.GenerateVerifier(), ExpiresAt: now.Add(requestLifetime)}
	if err := s.store.SaveSSORequest(ctx, r, now); err != nil {
		return Departure{}, err
	}
	return Departure{URL: d.address(state, r.Nonce, r.Verifier), Handle: handle}, nil
}

func key(state, handle string) []byte {
	sum := sha256.Sum256([]byte(state + "\n" + handle))
	return sum[:]
}

// Return is what the browser brings back.
type Return struct {
	State  string `json:"state"`
	Handle string `json:"handle"`
	Code   string `json:"code"`
}

// arrive finds the request an answer is for, and who the provider vouches for.
func (s *Service) arrive(ctx context.Context, back Return, prefix, userID string) (person, error) {
	if !strings.HasPrefix(back.State, prefix) {
		return person{}, permission.ErrNotFound
	}
	r, err := s.store.TakeSSORequest(ctx, key(back.State, back.Handle), s.now())
	if err != nil {
		return person{}, err
	}
	if r.UserID != userID {
		return person{}, errors.New("the request was someone else's")
	}
	return s.provider.redeem(ctx, back.Code, r.Nonce, r.Verifier)
}

// SignIn opens a session for the person the provider sent back, and returns the secret for the cookie. An
// account with a second factor gets an auth.ChallengeError instead.
func (s *Service) SignIn(ctx context.Context, back Return, from netip.Addr) (string, auth.Session, error) {
	if err := s.sessions.Attempt(ctx, from); err != nil {
		return "", auth.Session{}, err
	}
	who, err := s.arrive(ctx, back, signInPrefix, "")
	if err != nil {
		return "", auth.Session{}, s.refuse(ctx, "", from, "answer", ErrRefused, err)
	}
	identity, err := s.identityOf(ctx, who, from)
	if err != nil {
		return "", auth.Session{}, err
	}
	// Before the session: whether the account needs a second factor depends on its roles.
	if err := s.syncRoles(ctx, identity, who, from); err != nil {
		return "", auth.Session{}, err
	}
	s.sessions.Succeeded(ctx, from)
	return s.sessions.OpenWithIdentity(ctx, identity.UserID, identity.ID, from, who.ProvenAt)
}

// identityOf finds the account of a person by the issuer and the subject alone, or creates one.
func (s *Service) identityOf(ctx context.Context, who person, from netip.Addr) (Identity, error) {
	identity, err := s.store.UseIdentity(ctx, s.config.Issuer, who.Subject, shorten(who.Email), s.now())
	switch {
	case err == nil && identity.Disabled:
		return Identity{}, s.refuse(ctx, identity.UserID, from, "disabled", ErrUnknown, nil)
	case err == nil:
		return identity, nil
	case !errors.Is(err, permission.ErrNotFound):
		return Identity{}, err
	case !s.config.Create:
		return Identity{}, s.refuse(ctx, "", from, "unknown", ErrUnknown, nil)
	}
	return s.create(ctx, who, from)
}

// create makes an account for someone the site does not know. An email that an account has already is refused,
// never linked: the provider may let people choose theirs.
func (s *Service) create(ctx context.Context, who person, from netip.Addr) (Identity, error) {
	_, given := s.config.roles(who.claims)
	if len(given) == 0 {
		return Identity{}, s.refuse(ctx, "", from, "role", ErrNoRole, nil)
	}
	if !who.EmailVerified || accounts.CheckEmail(who.Email) != nil {
		return Identity{}, s.refuse(ctx, "", from, "email", ErrEmail, nil)
	}
	name := strings.TrimSpace(who.Name)
	if name == "" || utf8.RuneCountInString(name) > accounts.MaxName {
		name, _, _ = strings.Cut(who.Email, "@")
	}
	e := audit.New(ctx, audit.Actor{Kind: audit.User}, "accounts.ssoCreate", "")
	e.Address = from
	identity, err := s.store.CreateLinked(ctx, NewIdentity{Issuer: s.config.Issuer, Subject: who.Subject, Email: who.Email}, name, given, e)
	switch {
	case errors.Is(err, permission.ErrConflict):
		err = s.refuse(ctx, "", from, "email-taken", ErrEmailTaken, nil)
	case errors.Is(err, permission.ErrInvalid):
		err = s.refuse(ctx, "", from, "role", ErrNoRole, nil)
	}
	return identity, err
}

// syncRoles gives the account the roles its claims say. A claim that is absent gives none: providers leave out
// an empty one. The last technical administrator keeps their role, so that a mistake at the provider does not
// close the site.
func (s *Service) syncRoles(ctx context.Context, identity Identity, who person, from netip.Addr) error {
	managed, given := s.config.roles(who.claims)
	if len(managed) == 0 {
		return nil
	}
	e := audit.New(ctx, audit.Actor{Kind: audit.User, ID: identity.UserID}, "roles.ssoAssign", identity.UserID)
	e.Address = from
	e.Detail, _ = json.Marshal(map[string]any{"managed": managed, "given": given}) // strings always encode
	err := s.store.SetManagedRoles(ctx, identity.UserID, managed, given, e)
	if errors.Is(err, permission.ErrLastAdmin) {
		slog.Warn("the provider gives the last technical administrator no such role: they keep it", "user", identity.UserID)
		return nil
	}
	return err
}

// Link links the caller's account to the one they signed in with at the provider.
func (s *Service) Link(ctx context.Context, by auth.Session, back Return, from netip.Addr) error {
	user := by.Principal.UserID()
	who, err := s.arrive(ctx, back, linkPrefix, user)
	if err != nil {
		return s.refuse(ctx, user, from, "answer", ErrRefused, err)
	}
	e := audit.New(ctx, by.Principal.AuditActor(), "accounts.ssoLink", user)
	e.Address = from
	err = s.store.LinkIdentity(ctx, NewIdentity{UserID: user, Issuer: s.config.Issuer, Subject: who.Subject, Email: shorten(who.Email)}, e)
	if errors.Is(err, permission.ErrConflict) {
		return s.refuse(ctx, user, from, "taken", ErrTaken, nil)
	}
	return err
}

// refuse records a refusal and its kind. The cause, which may quote the provider, goes to the server's log.
func (s *Service) refuse(ctx context.Context, userID string, from netip.Addr, reason string, err, cause error) error {
	if errors.Is(cause, errUnreachable) {
		return cause
	}
	if cause != nil {
		slog.Warn("a single sign-on was refused", "reason", reason, "error", cause)
	}
	e := audit.New(ctx, audit.Actor{Kind: audit.Anonymous}, "session.ssoRefused", userID)
	e.Address = from
	e.Detail = json.RawMessage(`{"reason":"` + reason + `"}`)
	return errors.Join(err, s.store.Append(ctx, e))
}

// shorten bounds an email that is only shown.
func shorten(email string) string {
	if len(email) > accounts.MaxEmail {
		return ""
	}
	return strings.ToValidUTF8(email, "")
}

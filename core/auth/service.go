package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// Credential is a stored token with what authentication needs besides it.
type Credential struct {
	Token
	Hash          []byte
	OwnerDisabled bool
}

// TokenStore persists tokens. Every write appends its audit event in the same transaction.
type TokenStore interface {
	// CreateToken stores t with the hash of its secret and returns it with its ID and creation time.
	// The store sets the event's target to the new token's ID.
	CreateToken(ctx context.Context, t Token, hash []byte, e audit.Event) (Token, error)
	// CredentialByHash returns the token with this hash, or ErrNotFound.
	CredentialByHash(ctx context.Context, hash []byte) (Credential, error)
	Token(ctx context.Context, id string) (Token, error)
	Tokens(ctx context.Context, ownerID string) ([]Token, error)
	RevokeToken(ctx context.Context, id string, at time.Time, e audit.Event) error
	// UseToken records the last use of a token; the first use from an address also records e.
	UseToken(ctx context.Context, id string, at time.Time, from netip.Addr, e audit.Event) error
}

// Permissions returns a user's current permissions and roles; permission.Service implements it.
type Permissions interface {
	For(ctx context.Context, userID string) (*permission.Set, error)
	RolesOf(ctx context.Context, userID string) ([]permission.Role, error)
}

// Service creates, revokes and authenticates tokens.
type Service struct {
	store       TokenStore
	permissions Permissions
	now         func() time.Time
}

// NewService returns a token service.
func NewService(store TokenStore, permissions Permissions) *Service {
	return &Service{store: store, permissions: permissions, now: time.Now}
}

// NewToken is a token request.
type NewToken struct {
	Kind Kind
	Name string
	// OwnerID names the agent's account for an agent token; other tokens belong to their creator.
	OwnerID      string
	Restrictions Restrictions
	ExpiresAt    time.Time
}

var (
	manageAgents   = capability.Permission{Resource: "agents", Action: capability.Manage}
	manageSettings = capability.Permission{Resource: "settings", Action: capability.Manage}
	manageUsers    = capability.Permission{Resource: "users", Action: capability.Manage}
)

// CreateToken creates a token and returns its secret, which is never available again. Only a signed-in
// user with full access creates tokens: a token cannot mint another one, and a token created from a
// session never outlives the token that opened it (ADR 0052). Agent tokens need agents.manage and public read
// tokens settings.manage; MCP and agent tokens never hold publish, delete, users, settings, schema or
// extensions, whatever their owner holds.
func (s *Service) CreateToken(ctx context.Context, by *Principal, req NewToken) (Token, Secret, error) {
	if err := s.mayCreate(ctx, by, &req); err != nil {
		return Token{}, Secret{}, err
	}
	if err := s.check(req); err != nil {
		return Token{}, Secret{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	secret := newSecret(req.Kind)
	t := Token{
		Kind: req.Kind, OwnerID: req.OwnerID, Name: req.Name, Restrictions: req.Restrictions, ExpiresAt: req.ExpiresAt,
		DisplayPrefix: secret.value[:displayLength],
	}
	t, err := s.store.CreateToken(ctx, t, hash(secret.value), audit.New(ctx, by.AuditActor(), "tokens.create", ""))
	if err != nil {
		return Token{}, Secret{}, err
	}
	return t, secret, nil
}

func (s *Service) mayCreate(ctx context.Context, by *Principal, req *NewToken) error {
	if by == nil || !by.FullAccess() {
		return fmt.Errorf("only a signed-in user creates tokens: %w", ErrForbidden)
	}
	if err := s.mayCreateKind(ctx, by, req); err != nil {
		return err
	}
	if by.token != nil && !by.token.ExpiresAt.IsZero() && (req.ExpiresAt.IsZero() || req.ExpiresAt.After(by.token.ExpiresAt)) {
		return fmt.Errorf("%w: it cannot expire later than the token you signed in with, on %s",
			ErrInvalid, by.token.ExpiresAt.UTC().Format(time.DateOnly))
	}
	return nil
}

func (s *Service) mayCreateKind(ctx context.Context, by *Principal, req *NewToken) error {
	switch req.Kind {
	case Agent:
		if !by.Allows(manageAgents) {
			return fmt.Errorf("agent tokens need %s: %w", manageAgents, ErrForbidden)
		}
		return s.mayActAsAgent(ctx, by, req.OwnerID)
	case PublicRead:
		if !by.Allows(manageSettings) {
			return fmt.Errorf("public read tokens need %s: %w", manageSettings, ErrForbidden)
		}
	}
	req.OwnerID = by.userID
	return nil
}

// mayActAsAgent checks the account an agent token is bound to: it holds agent roles only (ADR 0016),
// each of which by could give itself, so that an agent token never borrows another user's permissions.
func (s *Service) mayActAsAgent(ctx context.Context, by *Principal, account string) error {
	if account == "" {
		return fmt.Errorf("%w: an agent token names the agent's account", ErrInvalid)
	}
	roles, err := s.permissions.RolesOf(ctx, account)
	if err != nil {
		return err
	}
	if len(roles) == 0 {
		return fmt.Errorf("%w: the agent's account has no agent role", ErrInvalid)
	}
	for _, r := range roles {
		if !r.ForAgents {
			return fmt.Errorf("agent token for an account with the non-agent role %q: %w", r.Handle, ErrForbidden)
		}
		if err := permission.Covers(by, r); err != nil {
			return fmt.Errorf("%w: %w", ErrForbidden, err)
		}
	}
	return nil
}

func (s *Service) check(req NewToken) error {
	now := s.now()
	switch {
	case !req.Kind.valid():
		return fmt.Errorf("unknown kind %q", req.Kind)
	case req.Name == "" || len(req.Name) > maxNameLength:
		return fmt.Errorf("the name must have 1 to %d characters", maxNameLength)
	case req.ExpiresAt.IsZero() && req.Kind != PublicRead:
		return errors.New("an expiry is required")
	case !req.ExpiresAt.IsZero() && !req.ExpiresAt.After(now):
		return errors.New("the expiry is in the past")
	case req.ExpiresAt.After(now.Add(maxLifetime)):
		return errors.New("a token lives at most one year")
	}
	return req.checkRestrictions()
}

func (req NewToken) checkRestrictions() error {
	for _, c := range req.Restrictions.Collections {
		if _, err := capability.ParsePermission("entries:" + c + ".read"); err != nil {
			return fmt.Errorf("collection %q: %w", c, err)
		}
	}
	for _, a := range req.Restrictions.Actions {
		p, err := capability.ParsePermission("entries:any." + string(a))
		if err != nil {
			return fmt.Errorf("action %q: %w", a, err)
		}
		if !(Token{Kind: req.Kind}).permits(p) {
			return fmt.Errorf("a %s token can never %s (ADR 0013)", req.Kind, a)
		}
	}
	for _, n := range req.Restrictions.Networks {
		if !n.IsValid() {
			return fmt.Errorf("invalid network %v", n)
		}
	}
	return nil
}

// Tokens lists the tokens of the caller; their secrets are never available again.
func (s *Service) Tokens(ctx context.Context, by *Principal) ([]Token, error) {
	if by == nil {
		return nil, ErrUnauthenticated
	}
	return s.store.Tokens(ctx, by.userID)
}

// RevokeToken revokes a token at once. Its owner may revoke it, as may a holder of users.manage, or of
// agents.manage for an agent token.
func (s *Service) RevokeToken(ctx context.Context, by *Principal, id string) error {
	if by == nil {
		return ErrUnauthenticated
	}
	t, err := s.store.Token(ctx, id)
	if err != nil {
		return err
	}
	allowed := t.OwnerID == by.userID || by.Allows(manageUsers) || (t.Kind == Agent && by.Allows(manageAgents))
	if !allowed {
		return fmt.Errorf("revoke token: %w", ErrForbidden)
	}
	return s.store.RevokeToken(ctx, id, s.now(), audit.New(ctx, by.AuditActor(), "tokens.revoke", id))
}

// Authenticate turns a presented token into a principal. Every refusal is ErrInvalidToken; other
// errors are failures of the store.
func (s *Service) Authenticate(ctx context.Context, raw string, from netip.Addr) (*Principal, error) {
	if _, ok := parseSecret(raw); !ok {
		return nil, ErrInvalidToken
	}
	presented := hash(raw)
	c, err := s.store.CredentialByHash(ctx, presented)
	if errors.Is(err, ErrNotFound) {
		return nil, ErrInvalidToken
	}
	if err != nil {
		return nil, err
	}
	now := s.now()
	// The lookup already matched the hash; comparing again in constant time keeps a store that matches
	// loosely (or a cache in front of it) from ever accepting another token.
	if subtle.ConstantTimeCompare(c.Hash, presented) != 1 || c.OwnerDisabled || !c.usableAt(now, from) {
		return nil, ErrInvalidToken
	}
	owner, err := s.permissions.For(ctx, c.OwnerID)
	if err != nil {
		return nil, err
	}
	p := &Principal{userID: c.OwnerID, owner: owner, token: &c.Token}
	e := audit.New(ctx, p.AuditActor(), "tokens.newAddress", c.ID)
	e.Address = from
	if err := s.store.UseToken(ctx, c.ID, now, from, e); err != nil {
		return nil, err
	}
	return p, nil
}

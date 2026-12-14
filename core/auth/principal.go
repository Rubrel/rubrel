package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// Errors returned by the package; test them with errors.Is.
var (
	// ErrUnauthenticated reports a call without a principal: no token was presented.
	ErrUnauthenticated = errors.New("not authenticated")
	// ErrInvalidToken reports a token that is malformed, unknown, revoked, expired, used from an address
	// outside its networks, or whose owner is disabled. The reasons are not told apart, so that the
	// answer reveals nothing about which tokens exist.
	ErrInvalidToken = errors.New("invalid token")
	ErrForbidden    = errors.New("permission denied")
	ErrInvalid      = errors.New("invalid token request")
	ErrNotFound     = errors.New("not found")
)

// Principal is an authenticated caller: a user (signed in to the admin) or a token acting for its
// owner. A token's permissions are its owner's current permissions narrowed by the token, computed on
// every request: removing a permission from a user removes it from all their tokens at once.
type Principal struct {
	userID string
	owner  *permission.Set
	token  *Token
	// session marks an admin session opened with token (ADR 0046): the token's restrictions still
	// apply, and the actor is the user.
	session bool
}

var (
	_ permission.Actor      = (*Principal)(nil)
	_ capability.Authorizer = (*Principal)(nil)
	_ capability.Authorizer = Authorizer()
	_ permission.Holder     = (*Principal)(nil)
)

// UserPrincipal returns the principal of a signed-in user. The admin session layer creates it.
func UserPrincipal(userID string, permissions *permission.Set) *Principal {
	return &Principal{userID: userID, owner: permissions}
}

// UserID returns the user acting, or owning the token.
func (p *Principal) UserID() string { return p.userID }

// Token returns the token used, if any.
func (p *Principal) Token() (Token, bool) {
	if p.token == nil {
		return Token{}, false
	}
	return *p.token, true
}

// PublishedOnly reports whether the caller may only read published content (public read tokens).
func (p *Principal) PublishedOnly() bool { return p.token != nil && p.token.Kind == PublicRead }

// AuditActor implements permission.Actor.
func (p *Principal) AuditActor() audit.Actor {
	switch {
	case p.token == nil || p.session:
		return audit.Actor{Kind: audit.User, ID: p.userID}
	case p.token.Kind == Agent:
		return audit.Actor{Kind: audit.Agent, ID: p.userID}
	}
	return audit.Actor{Kind: audit.Token, ID: p.token.ID}
}

// Scope implements permission.Holder: the owner's scope, if the token permits the permission.
func (p *Principal) Scope(perm capability.Permission) (permission.Scope, bool) {
	scope, ok := p.owner.Scope(perm)
	if !ok || (p.token != nil && !p.token.permits(perm)) {
		return "", false
	}
	return scope, true
}

// Allows reports whether the caller holds perm with any scope.
func (p *Principal) Allows(perm capability.Permission) bool {
	_, ok := p.Scope(perm)
	return ok
}

// Unrestricted implements permission.Holder. A token is never unrestricted, even its owner's is; a
// session with full access is its owner.
func (p *Principal) Unrestricted() bool {
	return (p.token == nil || p.FullAccess()) && p.owner.Unrestricted()
}

// FullAccess reports whether the caller is a signed-in person whom nothing narrows: a passkey session,
// or a session opened with an unrestricted personal token (ADR 0052). Only such a caller changes
// accounts, roles and credentials.
func (p *Principal) FullAccess() bool {
	if p.token == nil {
		return true
	}
	return p.session && p.token.unrestricted()
}

// FieldAccess implements permission.Holder.
func (p *Principal) FieldAccess(collection, field string) permission.FieldAccess {
	return p.owner.FieldAccess(collection, field)
}

// RestrictedFields implements permission.Holder.
func (p *Principal) RestrictedFields(collection string) map[string]permission.FieldAccess {
	return p.owner.RestrictedFields(collection)
}

// Authorize implements capability.Authorizer. It answers whether the caller may use the capability
// at all; with an own scope, the handler still checks that the target is the caller's (Scope).
func (p *Principal) Authorize(_ context.Context, perm capability.Permission) error {
	if !p.Allows(perm) {
		return fmt.Errorf("%s: %w", perm, ErrForbidden)
	}
	return nil
}

type principalKey struct{}

// WithPrincipal returns ctx carrying p.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFrom returns the caller carried by ctx; there is none for an anonymous request.
func PrincipalFrom(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(*Principal)
	return p, ok && p != nil
}

// Authorizer returns the capability.Authorizer that checks the principal carried by the context, and
// refuses anonymous calls (deny by default).
func Authorizer() capability.Authorizer { return contextAuthorizer{} }

type contextAuthorizer struct{}

func (contextAuthorizer) Authorize(ctx context.Context, perm capability.Permission) error {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return fmt.Errorf("%s: %w", perm, ErrUnauthenticated)
	}
	return p.Authorize(ctx, perm)
}

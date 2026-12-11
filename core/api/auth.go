package api

import (
	"context"
	"errors"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/problem"
)

// Authentication and permissions are not implemented here: they come with the permission lot
// (ADR 0013). This file is the seam they plug into.
//
//   - Authentication is an HTTP middleware (server.Config.Authenticate) that puts the actor in the
//     request context.
//   - Authorization is a capability.Authorizer, the same interface the capability registry uses, so
//     the API and every generated surface share one permission check.
//
// Deny by default (ADR 0013): without an Authorizer, every request is refused.

// ErrUnauthenticated is what an Authorizer returns when the request carries no actor: the API answers
// 401 instead of 403 or 404.
var ErrUnauthenticated = errors.New("unauthenticated")

// DenyAll refuses every request as unauthenticated. It is the default Authorizer.
type DenyAll struct{}

// Authorize implements capability.Authorizer.
func (DenyAll) Authorize(context.Context, capability.Permission) error { return ErrUnauthenticated }

// AllowAll grants every permission to every request. It exists for local development before
// authentication lands; the server binary only accepts it on a loopback address.
type AllowAll struct{}

// Authorize implements capability.Authorizer.
func (AllowAll) Authorize(context.Context, capability.Permission) error { return nil }

// Permissions of the API, in the ADR 0013 format.
func entriesPermission(collection string, action capability.Action) capability.Permission {
	return capability.Permission{Resource: "entries", Qualifier: collection, Action: action}
}

var (
	readSchema   = capability.Permission{Resource: "schema", Action: capability.Read}
	manageSchema = capability.Permission{Resource: "schema", Action: capability.Manage}
)

// authorize checks a permission before a handler touches the service. A refused read answers 404, as
// if the target did not exist, so that the response does not reveal it (ADR 0011).
func (h *Handlers) authorize(ctx context.Context, p capability.Permission) error {
	err := h.authz.Authorize(ctx, p)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrUnauthenticated):
		return Problem(ctx, problem.New(problem.Unauthenticated, ""))
	case p.ReadOnly():
		return Problem(ctx, problem.New(problem.NotFound, ""))
	}
	return Problem(ctx, problem.New(problem.Forbidden, ""))
}

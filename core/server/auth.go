package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/problem"
)

// Authentication reads the API token of each request (ADR 0013): a request without one goes on
// anonymously and is refused by the Authorizer wherever a permission is needed; a refused token stops
// with a 401 problem, a failure of the token store with a 500 problem carrying only the request ID.
func Authentication(tokens *auth.Service) func(http.Handler) http.Handler {
	return auth.Authenticator{
		Tokens: tokens,
		OnError: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(err, auth.ErrInvalidToken) {
				writeProblem(w, r, problem.New(problem.Unauthenticated, ""))
				return
			}
			writeProblem(w, r, err)
		},
	}.Wrap
}

// Authorizer checks the permissions of the principal that Authentication put in the request context.
// No principal is api.ErrUnauthenticated, which the API answers with 401.
func Authorizer() capability.Authorizer { return principalAuthorizer{} }

type principalAuthorizer struct{}

func (principalAuthorizer) Authorize(ctx context.Context, perm capability.Permission) error {
	err := auth.Authorizer().Authorize(ctx, perm)
	if errors.Is(err, auth.ErrUnauthenticated) {
		return fmt.Errorf("%w: %w", api.ErrUnauthenticated, err)
	}
	return err
}

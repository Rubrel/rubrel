package totp

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/problem"
)

// answer is a code, with the challenge it answers when signing in.
type answer struct {
	Challenge string `json:"challenge,omitempty"`
	Code      string `json:"code"`
}

// Routes returns the routes of the second factor for the account handler.
func Routes(s *Service) accountshttp.Extension {
	public, admin := accountshttp.PublicPrefix, accountshttp.AdminPrefix
	return accountshttp.Extension{
		Public: map[string]accountshttp.Public{"POST " + public + "second-factor": s.signInRoute},
		SignedIn: map[string]accountshttp.SignedIn{
			"POST " + admin + "second-factor": func(r *http.Request, by auth.Session) (any, error) {
				made, err := s.Begin(r.Context(), by)
				if err != nil {
					return nil, problemOf(err)
				}
				return map[string]string{"secret": made.Secret, "uri": made.URI}, nil
			},
			"POST " + admin + "second-factor/confirm": s.withCode(func(ctx context.Context, by auth.Session, code string, r *http.Request) (any, error) {
				return codesView(s.Confirm(ctx, by, code, auth.RemoteAddr(r)))
			}),
			"POST " + admin + "reauth/code": s.withCode(func(ctx context.Context, by auth.Session, code string, r *http.Request) (any, error) {
				return nil, problemOf(s.Reauthenticate(ctx, by, code, auth.RemoteAddr(r)))
			}),
			"POST " + admin + "recovery-codes": func(r *http.Request, by auth.Session) (any, error) {
				return codesView(s.NewRecoveryCodes(r.Context(), by))
			},
		},
	}
}

func (s *Service) withCode(serve func(context.Context, auth.Session, string, *http.Request) (any, error)) accountshttp.SignedIn {
	return func(r *http.Request, by auth.Session) (any, error) {
		var body answer
		if err := accountshttp.Read(r, &body); err != nil {
			return nil, err
		}
		return serve(r.Context(), by, body.Code, r)
	}
}

func (s *Service) signInRoute(w http.ResponseWriter, r *http.Request) (any, error) {
	var body answer
	if err := accountshttp.Read(r, &body); err != nil {
		return nil, err
	}
	ctx := auth.WithUserAgent(r.Context(), r.UserAgent())
	secret, session, err := s.SignIn(ctx, body.Challenge, body.Code, auth.RemoteAddr(r))
	if err != nil {
		return nil, problemOf(err)
	}
	http.SetCookie(w, auth.Cookie(secret, int(time.Until(session.ExpiresAt).Seconds())))
	return nil, nil
}

// problemOf words the refusals of this package; others are the account handler's.
func problemOf(err error) error {
	switch {
	case errors.Is(err, auth.ErrSecondFactor):
		// Not a 401, which would say that the session ended.
		return problem.New(problem.Forbidden, "This code was not accepted. Each code works once, for a short time.")
	case errors.Is(err, ErrInvalid):
		return problem.New(problem.ValidationFailed, err.Error())
	}
	return err
}

func codesView(codes []string, err error) (any, error) {
	if err != nil {
		return nil, problemOf(err)
	}
	return map[string][]string{"recovery_codes": append([]string{}, codes...)}, nil
}

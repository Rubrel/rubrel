package passwords

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/problem"
)

type credentials struct {
	Email    string `json:"email,omitempty"`
	Code     string `json:"code,omitempty"`
	Password string `json:"password"`
}

// Routes returns the password routes of the account handler.
func Routes(s *Service) accountshttp.Extension {
	public, admin := accountshttp.PublicPrefix, accountshttp.AdminPrefix
	return accountshttp.Extension{
		Methods: map[string]func(context.Context) (any, error){"passwords": func(ctx context.Context) (any, error) { return s.store.PasswordsOn(ctx) }},
		Public: map[string]accountshttp.Public{
			"POST " + public + "password": s.opening(func(ctx context.Context, c credentials, from netip.Addr) (string, auth.Session, error) {
				return s.SignIn(ctx, c.Email, c.Password, from)
			}),
			"POST " + public + "password/reset": s.opening(func(ctx context.Context, c credentials, from netip.Addr) (string, auth.Session, error) {
				return s.Reset(ctx, c.Code, c.Password, from)
			}),
		},
		SignedIn: map[string]accountshttp.SignedIn{
			"PUT " + admin + "password": func(r *http.Request, by auth.Session) (any, error) {
				var body credentials
				if err := accountshttp.Read(r, &body); err != nil {
					return nil, err
				}
				return nil, problemOf(s.Set(r.Context(), by, body.Password))
			},
			"POST " + admin + "reauth/password": func(r *http.Request, by auth.Session) (any, error) {
				var body credentials
				if err := accountshttp.Read(r, &body); err != nil {
					return nil, err
				}
				return nil, problemOf(s.Reauthenticate(r.Context(), by, body.Password, auth.RemoteAddr(r)))
			},
		},
	}
}

// opening serves a route that opens a session, or answers with the challenge of the second factor.
func (s *Service) opening(open func(context.Context, credentials, netip.Addr) (string, auth.Session, error)) accountshttp.Public {
	return func(w http.ResponseWriter, r *http.Request) (any, error) {
		var body credentials
		if err := accountshttp.Read(r, &body); err != nil {
			return nil, err
		}
		secret, session, err := open(auth.WithUserAgent(r.Context(), r.UserAgent()), body, auth.RemoteAddr(r))
		var challenged auth.ChallengeError
		if errors.As(err, &challenged) {
			return map[string]string{"challenge": challenged.Challenge}, nil // no cookie yet
		}
		if err != nil {
			return nil, problemOf(err)
		}
		http.SetCookie(w, auth.Cookie(secret, int(time.Until(session.ExpiresAt).Seconds())))
		return nil, nil
	}
}

// problemOf words the refusals of this package; others are the account handler's.
func problemOf(err error) error {
	switch {
	case errors.Is(err, ErrRefused):
		// Not a 401, which would say that the session ended.
		return problem.New(problem.Forbidden, "This email and password were not accepted.")
	case errors.Is(err, auth.ErrSecondFactor):
		return problem.New(problem.Forbidden, "This password was not accepted. With an authenticator app, give its code instead.")
	case errors.Is(err, auth.ErrInvalidToken):
		return problem.New(problem.Forbidden, "This code does not work: it may have been used or have expired.")
	case errors.Is(err, auth.ErrFactorFirst):
		return problem.New(problem.Forbidden, "Your role needs a second factor, and your account has none. Sign in with a token to add one, or ask an administrator for a sign-in code.")
	case errors.Is(err, ErrOff):
		return problem.New(problem.Forbidden, "This site does not use passwords.")
	case errors.Is(err, ErrInvalid):
		return problem.New(problem.ValidationFailed, err.Error())
	}
	return err
}

package sso

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/problem"
)

// Routes returns the single sign-on routes of the account handler. Without a service, when no provider is
// configured, it only says so.
func Routes(s *Service) accountshttp.Extension {
	name := ""
	if s != nil {
		name = s.config.Name
	}
	e := accountshttp.Extension{
		Methods: map[string]func(context.Context) (any, error){"sso": func(context.Context) (any, error) { return name, nil }},
	}
	if s == nil {
		return e
	}
	public, admin := accountshttp.PublicPrefix, accountshttp.AdminPrefix
	e.Public = map[string]accountshttp.Public{
		"POST " + public + "sso/start": func(_ http.ResponseWriter, r *http.Request) (any, error) {
			d, err := s.Depart(r.Context())
			return d, problemOf(err)
		},
		"POST " + public + "sso": accountshttp.Opening(func(r *http.Request) (string, auth.Session, error) {
			var back Return
			if err := accountshttp.Read(r, &back); err != nil {
				return "", auth.Session{}, err
			}
			secret, session, err := s.SignIn(auth.WithUserAgent(r.Context(), r.UserAgent()), back, auth.RemoteAddr(r))
			return secret, session, problemOf(err)
		}),
	}
	e.SignedIn = map[string]accountshttp.SignedIn{
		"POST " + admin + "sso/start": func(r *http.Request, by auth.Session) (any, error) {
			d, err := s.DepartToLink(r.Context(), by)
			return d, problemOf(err)
		},
		"POST " + admin + "sso": func(r *http.Request, by auth.Session) (any, error) {
			var back Return
			if err := accountshttp.Read(r, &back); err != nil {
				return nil, err
			}
			return nil, problemOf(s.Link(r.Context(), by, back, auth.RemoteAddr(r)))
		},
	}
	return e
}

var refusals = map[error]string{
	ErrRefused:    "This sign-in was not accepted. It may have taken too long: start again.",
	ErrUnknown:    "No account of this site is linked to yours. Sign in another way, then link it from your profile, or ask an administrator.",
	ErrNoRole:     "Your account gives you no role on this site. Ask an administrator.",
	ErrEmail:      "Your account has no verified email address, which this site needs.",
	ErrEmailTaken: "An account of this site has your email address. Sign in to it another way, then link yours from your profile.",
	ErrTaken:      "One of these two accounts is already linked.",
}

// problemOf words the refusals of this package; others are the account handler's.
func problemOf(err error) error {
	if errors.Is(err, errUnreachable) {
		slog.Error("single sign-on is not working", "error", err)
		return problem.New(problem.Internal, "The sign-in service does not answer. Try again later, or sign in another way.")
	}
	for refusal, detail := range refusals {
		if errors.Is(err, refusal) {
			return problem.New(problem.Forbidden, detail) // not a 401, which would say that the session ended
		}
	}
	return err
}

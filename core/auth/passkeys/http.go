package passkeys

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/problem"
)

// The bodies of the routes: a challenge to answer, then its answer as the browser's toJSON() gives it.
type challenge struct {
	Ceremony string `json:"ceremony"`
	Options  any    `json:"options"`
}

type response struct {
	Ceremony   string          `json:"ceremony"`
	Name       string          `json:"name,omitempty"`
	Credential json.RawMessage `json:"credential"`
}

// Routes returns the passkey routes of the account handler. Without a service, when no passkey origin
// is configured, it only says that passkeys are off.
func Routes(s *Service) accountshttp.Extension {
	public, admin := accountshttp.PublicPrefix, accountshttp.AdminPrefix
	e := accountshttp.Extension{
		SignedIn: map[string]accountshttp.SignedIn{},
		// The sign-in screen asks before anyone is signed in.
		Public: map[string]accountshttp.Public{
			"POST " + public + "methods": func(http.ResponseWriter, *http.Request) (any, error) {
				return map[string]bool{"passkeys": s != nil}, nil
			},
		},
	}
	if s == nil {
		return e
	}
	e.Public["POST "+public+"passkey/options"] = s.signInOptions
	e.Public["POST "+public+"passkey"] = s.signInRoute
	e.SignedIn["POST "+admin+"passkeys/options"] = challenged(s.BeginRegistration)
	e.SignedIn["POST "+admin+"passkeys"] = s.registerRoute
	e.SignedIn["POST "+admin+"recovery-codes"] = func(r *http.Request, by auth.Session) (any, error) {
		return codesView(s.NewRecoveryCodes(r.Context(), by))
	}
	e.SignedIn["POST "+admin+"reauth/passkey/options"] = challenged(s.BeginReauth)
	e.SignedIn["POST "+admin+"reauth/passkey"] = s.reauthRoute
	return e
}

// problemOf words the refusals of this package; others are the account handler's.
func problemOf(err error) error {
	switch {
	case errors.Is(err, ErrRefused):
		// Not a 401, which would say that the session ended.
		return problem.New(problem.Forbidden, "This passkey was not accepted.")
	case errors.Is(err, ErrInvalid):
		return problem.New(problem.ValidationFailed, err.Error())
	}
	return err
}

func (s *Service) signInOptions(_ http.ResponseWriter, r *http.Request) (any, error) {
	handle, options, err := s.BeginSignIn(r.Context(), auth.RemoteAddr(r))
	if err != nil {
		return nil, err
	}
	return challenge{handle, options}, nil
}

func (s *Service) signInRoute(w http.ResponseWriter, r *http.Request) (any, error) {
	var body response
	if err := accountshttp.Read(r, &body); err != nil {
		return nil, err
	}
	ctx := auth.WithUserAgent(r.Context(), r.UserAgent())
	secret, session, err := s.SignIn(ctx, body.Ceremony, body.Credential, auth.RemoteAddr(r))
	if err != nil {
		return nil, problemOf(err)
	}
	http.SetCookie(w, auth.Cookie(secret, int(time.Until(session.ExpiresAt).Seconds())))
	return nil, nil
}

func challenged(begin func(context.Context, auth.Session) (string, any, error)) accountshttp.SignedIn {
	return func(r *http.Request, by auth.Session) (any, error) {
		handle, options, err := begin(r.Context(), by)
		if err != nil {
			return nil, problemOf(err)
		}
		return challenge{handle, options}, nil
	}
}

func codesView(codes []string, err error) (any, error) {
	if err != nil {
		return nil, problemOf(err)
	}
	return map[string][]string{"recovery_codes": append([]string{}, codes...)}, nil
}

func (s *Service) registerRoute(r *http.Request, by auth.Session) (any, error) {
	var body response
	if err := accountshttp.Read(r, &body); err != nil {
		return nil, err
	}
	return codesView(s.Register(r.Context(), by, body.Ceremony, body.Name, body.Credential))
}

func (s *Service) reauthRoute(r *http.Request, by auth.Session) (any, error) {
	var body response
	if err := accountshttp.Read(r, &body); err != nil {
		return nil, err
	}
	return nil, problemOf(s.Reauthenticate(r.Context(), by, body.Ceremony, body.Credential, auth.RemoteAddr(r)))
}

// Package accountshttp serves the account administration of the admin (ADR 0052): /api/v1/admin/ to a
// signed-in person, /api/v1/auth/ to someone signing in. Like /api/v1/session these are the admin's own
// routes, not part of the public API: a bearer token is refused.
package accountshttp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/problem"
)

// The two prefixes the handler serves.
const (
	AdminPrefix  = "/api/v1/admin/"
	PublicPrefix = "/api/v1/auth/"
)

// ReauthHeader marks a refusal that a fresh proof of identity lifts.
const ReauthHeader = "Rubrel-Reauthenticate"

const maxBody = 64 << 10

// Extension adds routes of the same two kinds: passkeys add theirs.
type Extension struct {
	SignedIn map[string]SignedIn
	Public   map[string]Public
	// Methods says which ways to sign in the site has, by name: the sign-in screen asks before anyone is signed in.
	Methods map[string]func(context.Context) (any, error)
	// Limits raises the size of the body a signed-in route reads, by route pattern: a file upload. The
	// route reads the body itself and keeps within what it asked for. Every other route reads 64 KiB.
	Limits map[string]int64
}

type handler struct {
	accounts *accounts.Service
	sessions *auth.Sessions
	origin   *http.CrossOriginProtection
}

// SignedIn serves one route for an open session: it returns the body to send, nil for none.
type SignedIn func(r *http.Request, by auth.Session) (any, error)

// Public serves one route to someone signing in, whose request came from this origin and carries JSON.
// It may set a cookie; it returns the body to send, nil for none.
type Public func(w http.ResponseWriter, r *http.Request) (any, error)

// New returns the handler of both prefixes.
func New(service *accounts.Service, sessions *auth.Sessions, extensions ...Extension) http.Handler {
	h := &handler{accounts: service, sessions: sessions, origin: http.NewCrossOriginProtection()}
	mux := http.NewServeMux()
	methods := map[string]func(context.Context) (any, error){}
	own := Extension{SignedIn: h.routes(), Public: map[string]Public{
		"POST " + PublicPrefix + "invitation": h.redeem, "POST " + PublicPrefix + "methods": listMethods(methods),
	}}
	for _, e := range append(extensions, own) {
		maps.Copy(methods, e.Methods)
		for pattern, serve := range e.SignedIn {
			mux.Handle(pattern, h.withSession(serve, cmp.Or(e.Limits[pattern], maxBody)))
		}
		for pattern, serve := range e.Public {
			mux.Handle(pattern, h.public(serve))
		}
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		write(w, r, problem.New(problem.NotFound, "No such route."))
	})
	return mux
}

// Opening serves a route that opens a session, or answers with the challenge of the second factor.
func Opening(open func(r *http.Request) (secret string, session auth.Session, err error)) Public {
	return func(w http.ResponseWriter, r *http.Request) (any, error) {
		secret, session, err := open(r)
		var challenged auth.ChallengeError
		if errors.As(err, &challenged) {
			return map[string]string{"challenge": challenged.Challenge}, nil // no cookie yet
		}
		if err != nil {
			return nil, err
		}
		http.SetCookie(w, auth.Cookie(secret, int(time.Until(session.ExpiresAt).Seconds())))
		return nil, nil
	}
}

func listMethods(methods map[string]func(context.Context) (any, error)) Public {
	return func(_ http.ResponseWriter, r *http.Request) (any, error) {
		out := map[string]any{}
		for name, state := range methods {
			var err error
			if out[name], err = state(r.Context()); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
}

func (h *handler) routes() map[string]SignedIn {
	const (
		users = AdminPrefix + "users"
		user  = users + "/{id}"
		roles = AdminPrefix + "roles"
	)
	return map[string]SignedIn{
		"GET " + AdminPrefix + "me":                 h.me,
		"POST " + AdminPrefix + "reauth":            h.reauth,
		"GET " + users:                              listing("users", h.accounts.List, viewAccount),
		"POST " + users:                             h.addAccount,
		"GET " + user:                               h.getAccount,
		"PATCH " + user:                             h.rename,
		"PUT " + user + "/roles":                    h.setRoles,
		"POST " + user + "/disable":                 h.disable,
		"POST " + user + "/enable":                  h.enable,
		"POST " + user + "/code":                    h.code,
		"POST " + user + "/export":                  h.export,
		"POST " + user + "/erasure/preview":         h.previewErasure,
		"POST " + user + "/erasure":                 h.erase,
		"GET " + user + "/tokens":                   h.tokens,
		"GET " + user + "/sessions":                 h.openSessions,
		"DELETE " + user + "/sessions":              h.endSessions,
		"DELETE " + user + "/sessions/{session}":    h.endSession,
		"GET " + user + "/passkeys":                 h.passkeys,
		"DELETE " + user + "/passkeys/{passkey}":    h.removePasskey,
		"GET " + user + "/second-factor":            h.secondFactor,
		"DELETE " + user + "/second-factor":         h.removeSecondFactor,
		"GET " + user + "/password":                 h.password,
		"DELETE " + user + "/password":              h.removePassword,
		"GET " + user + "/identities":               h.identities,
		"DELETE " + user + "/identities/{identity}": h.removeIdentity,
		"PUT " + AdminPrefix + "sign-in":            h.turnPasswords,
		"PUT " + roles + "/{handle}/second-factor":  h.requireSecondFactor,
		"POST " + AdminPrefix + "tokens":            h.createToken,
		"DELETE " + AdminPrefix + "tokens/{id}":     h.revokeToken,
		"GET " + roles:                              listing("roles", h.accounts.AllRoles, viewRole),
		"POST " + roles:                             h.createRole,
		"PUT " + roles + "/{handle}":                h.updateRole,
		"DELETE " + roles + "/{handle}":             h.deleteRole,
		"GET " + AdminPrefix + "audit":              h.auditLog,
	}
}

func (h *handler) withSession(serve SignedIn, limit int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		by, ok := auth.SessionFrom(r.Context())
		if !ok {
			p := problem.New(problem.Unauthenticated, "Sign in to the admin.")
			if caller, token := auth.PrincipalFrom(r.Context()); token {
				p = problem.New(problem.Forbidden, "Accounts are administered by signed-in people, not by API tokens.")
				if err := h.accounts.RefuseToken(r.Context(), caller, r.Method+" "+r.URL.Path); err != nil {
					write(w, r, err)
					return
				}
			}
			write(w, r, p)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		body, err := serve(r, by)
		answer(w, r, body, err)
	})
}

func answer(w http.ResponseWriter, r *http.Request, body any, err error) {
	switch {
	case err != nil:
		fail(w, r, err)
	case body == nil:
		w.WriteHeader(http.StatusNoContent)
	default:
		respond(w, body)
	}
}

// public checks what stands for a session before someone signs in: the request comes from this origin
// and carries JSON, which a form on another site can send neither of.
func (h *handler) public(serve Public) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.origin.Check(r) != nil || r.Header.Get("Content-Type") != "application/json" {
			write(w, r, problem.New(problem.Forbidden, "Sign in from the admin."))
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		body, err := serve(w, r)
		answer(w, r, body, err)
	})
}

// redeem exchanges a sign-in or recovery code for a token.
func (h *handler) redeem(_ http.ResponseWriter, r *http.Request) (any, error) {
	var body struct {
		Code string `json:"code"`
	}
	if err := Read(r, &body); err != nil {
		return nil, err
	}
	token, err := h.sessions.Redeem(r.Context(), body.Code, auth.RemoteAddr(r))
	if errors.Is(err, auth.ErrInvalidToken) {
		return nil, problem.New(problem.Unauthenticated, "This code does not work: it may have been used or have expired.")
	}
	if err != nil {
		return nil, err
	}
	return map[string]string{"token": token.Reveal()}, nil
}

// read decodes a JSON body, refusing unknown fields so that a mistyped one is not silently ignored.
// Read reads the JSON object a request carries, and nothing else.
func Read(r *http.Request, into any) error {
	if r.Header.Get("Content-Type") != "application/json" {
		return problem.New(problem.MalformedRequest, "Send JSON.")
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return problem.New(problem.MalformedRequest, "The body is not the expected JSON object.")
	}
	return nil
}

func respond(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

// problems maps the errors of the services; anything else is an internal error with no detail.
var problems = []struct {
	err    error
	code   string
	detail string
}{
	{accounts.ErrReauth, problem.Forbidden, "Confirm your identity to do this."},
	{permission.ErrLastAdmin, problem.Conflict, "This would remove the last technical administrator who can sign in."},
	{accounts.ErrNotErasable, problem.Conflict, ""},
	{permission.ErrForbidden, problem.Forbidden, ""},
	{auth.ErrForbidden, problem.Forbidden, ""},
	{permission.ErrNotFound, problem.NotFound, ""},
	{auth.ErrNotFound, problem.NotFound, ""},
	{permission.ErrConflict, problem.Conflict, "It already exists, is still in use, or was changed since you read it."},
	{permission.ErrInvalid, problem.ValidationFailed, ""},
	{auth.ErrInvalid, problem.ValidationFailed, ""},
}

func problemOf(err error) error {
	for _, known := range problems {
		if errors.Is(err, known.err) {
			detail := known.detail
			if detail == "" && known.code != problem.NotFound {
				detail = err.Error() // the services' own words, which name no secret
			}
			return problem.New(known.code, detail)
		}
	}
	return err
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	var limited auth.RateLimitError
	if errors.As(err, &limited) {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(limited.RetryAfter.Seconds()))))
		err = problem.New(problem.RateLimited, "Too many failed attempts. Try again later.")
	}
	if errors.Is(err, accounts.ErrReauth) {
		w.Header().Set(ReauthHeader, "required")
	}
	write(w, r, problemOf(err))
}

func write(w http.ResponseWriter, r *http.Request, err error) {
	p := api.Problem(context.WithoutCancel(r.Context()), err)
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

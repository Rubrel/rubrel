// Package accountshttp serves the account administration of the admin (ADR 0052): /api/v1/admin/ to a
// signed-in person, /api/v1/auth/ to someone signing in. Like /api/v1/session these are the admin's own
// routes, not part of the public API: a bearer token is refused.
package accountshttp

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"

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

type handler struct {
	accounts *accounts.Service
	sessions *auth.Sessions
	origin   *http.CrossOriginProtection
}

// signedIn serves one route for an open session: it returns the body to send, nil for none.
type signedIn func(r *http.Request, by auth.Session) (any, error)

// New returns the handler of both prefixes.
func New(service *accounts.Service, sessions *auth.Sessions) http.Handler {
	h := &handler{accounts: service, sessions: sessions, origin: http.NewCrossOriginProtection()}
	mux := http.NewServeMux()
	for pattern, serve := range h.routes() {
		mux.Handle(pattern, h.withSession(serve))
	}
	mux.HandleFunc("POST "+PublicPrefix+"invitation", h.redeem)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		write(w, r, problem.New(problem.NotFound, "No such route."))
	})
	return mux
}

func (h *handler) routes() map[string]signedIn {
	const (
		users = AdminPrefix + "users"
		user  = users + "/{id}"
		roles = AdminPrefix + "roles"
	)
	return map[string]signedIn{
		"GET " + AdminPrefix + "me":              h.me,
		"POST " + AdminPrefix + "reauth":         h.reauth,
		"GET " + users:                           listing("users", h.accounts.List, viewAccount),
		"POST " + users:                          h.addAccount,
		"GET " + user:                            h.getAccount,
		"PATCH " + user:                          h.rename,
		"PUT " + user + "/roles":                 h.setRoles,
		"POST " + user + "/disable":              h.disable,
		"POST " + user + "/enable":               h.enable,
		"POST " + user + "/code":                 h.code,
		"GET " + user + "/tokens":                h.tokens,
		"GET " + user + "/sessions":              h.openSessions,
		"DELETE " + user + "/sessions":           h.endSessions,
		"DELETE " + user + "/sessions/{session}": h.endSession,
		"POST " + AdminPrefix + "tokens":         h.createToken,
		"DELETE " + AdminPrefix + "tokens/{id}":  h.revokeToken,
		"GET " + roles:                           listing("roles", h.accounts.AllRoles, viewRole),
		"POST " + roles:                          h.createRole,
		"PUT " + roles + "/{handle}":             h.updateRole,
		"DELETE " + roles + "/{handle}":          h.deleteRole,
		"GET " + AdminPrefix + "audit":           h.auditLog,
	}
}

func (h *handler) withSession(serve signedIn) http.Handler {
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
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		body, err := serve(r, by)
		switch {
		case err != nil:
			fail(w, r, err)
		case body == nil:
			w.WriteHeader(http.StatusNoContent)
		default:
			respond(w, body)
		}
	})
}

// redeem exchanges a sign-in code for a token. The caller has no session yet: like signing in, the
// request must come from this origin and carry JSON.
func (h *handler) redeem(w http.ResponseWriter, r *http.Request) {
	if h.origin.Check(r) != nil {
		write(w, r, problem.New(problem.Forbidden, "Sign in from the admin."))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	var body struct {
		Code string `json:"code"`
	}
	if err := read(r, &body); err != nil {
		fail(w, r, err)
		return
	}
	token, err := h.sessions.Redeem(r.Context(), body.Code, auth.RemoteAddr(r))
	if errors.Is(err, auth.ErrInvalidToken) {
		write(w, r, problem.New(problem.Unauthenticated, "This code does not work: it may have been used or have expired."))
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, map[string]string{"token": token.Reveal()})
}

// read decodes a JSON body, refusing unknown fields so that a mistyped one is not silently ignored.
func read(r *http.Request, into any) error {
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

package server

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/rubrel/rubrel/core/api/humaapi"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/problem"
)

// Admin sessions over HTTP (ADR 0046). /api/v1/session is the admin's own route, not part of the public
// API: POST signs in with a token (or answers with the challenge of the second factor), GET describes the session, DELETE signs out. On every other API
// route a request without an Authorization header may carry the session cookie instead; one that
// changes something must then repeat the session's CSRF value and come from this origin.

const (
	sessionPath = humaapi.Prefix + "/session"
	// sessionCookie has the __Host- prefix: browsers only accept it Secure, for this host and Path=/.
	sessionCookie = auth.CookieName
	csrfHeader    = "X-CSRF-Token"
	maxSignInBody = 4 << 10
)

// SessionView is what the admin learns about its session. It never holds a token.
type SessionView struct {
	User struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
	} `json:"user"`
	CSRF string `json:"csrf_token"`
	// Theme is the name of the active theme: the admin loads that theme's blocks and styles.
	Theme string `json:"theme,omitempty"`
	// SecondFactorDue says the session can only add a second factor (ADR 0096).
	SecondFactorDue bool      `json:"second_factor_due,omitempty"`
	ExpiresAt       time.Time `json:"expires_at"`
	// Permissions decide what the admin offers; the API checks every request whatever they say.
	Permissions struct {
		ManageSchema bool `json:"manage_schema"`
		ManageStyles bool `json:"manage_styles"`
		ReadUsers    bool `json:"read_users"`
		ReadAudit    bool `json:"read_audit"`
		// ManageSettings opens the settings for search engines and agents, and the redirects.
		ManageSettings bool `json:"manage_settings"`
		// ManageWebhooks opens the webhooks screen (ADR 0077).
		ManageWebhooks bool `json:"manage_webhooks"`
		// ManageHelp opens the screen where the help texts are overridden (ADR 0079).
		ManageHelp bool `json:"manage_help"`
		// ManageExtensions opens the screen of the modules and the extension points (F-EXT-02).
		ManageExtensions bool `json:"manage_extensions"`
		// ManageTemplates saves templates and changes the blocks they lock (ADR 0080).
		ManageTemplates bool `json:"manage_templates"`
		// ManageImports opens the WordPress import (ADR 0084).
		ManageImports bool `json:"manage_imports"`
		// ReadMedia opens the media library, when the server has one; DeleteMedia removes its files.
		ReadMedia   bool `json:"read_media"`
		DeleteMedia bool `json:"delete_media"`
	} `json:"permissions"`
}

func (g sessionGate) viewOf(s auth.Session) SessionView {
	v := SessionView{Theme: g.theme}
	v.User.ID, v.User.Email, v.User.Name = s.Principal.UserID(), s.Email, s.Name
	v.CSRF, v.ExpiresAt, v.SecondFactorDue = s.CSRF, s.ExpiresAt, s.SecondFactorDue
	v.Permissions.ManageSchema = s.Principal.Allows(capability.Permission{Resource: "schema", Action: capability.Manage})
	v.Permissions.ManageStyles = s.Principal.Allows(capability.Permission{Resource: "styles", Action: capability.Manage})
	// The account screens ask for these with scope all (ADR 0052).
	everywhere := func(resource string, action capability.Action) bool {
		scope, ok := s.Principal.Scope(capability.Permission{Resource: resource, Action: action})
		return ok && scope == permission.All
	}
	v.Permissions.ReadUsers, v.Permissions.ReadAudit = everywhere("users", capability.Read), everywhere("audit", capability.Read)
	v.Permissions.ManageSettings = s.Principal.Allows(capability.Permission{Resource: "settings", Action: capability.Manage})
	v.Permissions.ManageWebhooks = everywhere("webhooks", capability.Manage)
	v.Permissions.ManageHelp = everywhere("help", capability.Manage)
	v.Permissions.ManageExtensions = everywhere("extensions", capability.Manage)
	v.Permissions.ManageTemplates = everywhere("templates", capability.Manage)
	v.Permissions.ManageImports = everywhere("imports", capability.Manage)
	if g.media {
		v.Permissions.ReadMedia = s.Principal.Allows(capability.Permission{Resource: "assets", Action: capability.Read})
		v.Permissions.DeleteMedia = s.Principal.Allows(capability.Permission{Resource: "assets", Action: capability.Delete})
	}
	return v
}

// sessionGate authenticates API requests by their session cookie.
type sessionGate struct {
	sessions *auth.Sessions
	origin   *http.CrossOriginProtection
	theme    string
	// media says whether the server has a media library.
	media bool
	next  http.Handler
}

func withSessions(next http.Handler, sessions *auth.Sessions, theme string, media bool) http.Handler {
	return sessionGate{sessions: sessions, theme: theme, media: media, origin: http.NewCrossOriginProtection(), next: next}
}

func (g sessionGate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == sessionPath:
		g.serveSession(w, r)
	case r.Header.Get("Authorization") != "" || cookieOf(r) == "":
		g.next.ServeHTTP(w, r) // a token, or nobody: the token middleware and the Authorizer decide
	default:
		g.serveWithCookie(w, r)
	}
}

func (g sessionGate) serveWithCookie(w http.ResponseWriter, r *http.Request) {
	session, ok := g.resume(w, r)
	if !ok || !g.sameOrigin(w, r, session) {
		return
	}
	if session.SecondFactorDue && !openWithoutFactor[r.Method+" "+r.URL.Path] {
		writeProblem(w, r, problem.New(problem.Forbidden, "Your account needs a second factor: add a passkey or an authenticator app first."))
		return
	}
	g.next.ServeHTTP(w, r.WithContext(auth.WithSession(r.Context(), session)))
}

// openWithoutFactor is all that a session waiting for its second factor may do besides describing itself
// and signing out: add one, and prove who it is for that (ADR 0096). Everything else is refused, routes to
// come included.
var openWithoutFactor = map[string]bool{
	"GET " + accountshttp.AdminPrefix + "me":                     true,
	"GET " + accountshttp.AdminPrefix + "users/me/second-factor": true,
	"POST " + accountshttp.AdminPrefix + "second-factor":         true,
	"POST " + accountshttp.AdminPrefix + "second-factor/confirm": true,
	"POST " + accountshttp.AdminPrefix + "passkeys/options":      true,
	"POST " + accountshttp.AdminPrefix + "passkeys":              true,
	"POST " + accountshttp.AdminPrefix + "reauth":                true,
}

// resume opens the request's session, or writes the refusal.
func (g sessionGate) resume(w http.ResponseWriter, r *http.Request) (auth.Session, bool) {
	session, err := g.sessions.Resume(r.Context(), cookieOf(r), auth.RemoteAddr(r))
	switch {
	case errors.Is(err, auth.ErrNoSession):
		clearCookie(w)
		writeProblem(w, r, problem.New(problem.Unauthenticated, "Sign in again: the session has ended."))
	case err != nil:
		writeProblem(w, r, err)
	}
	return session, err == nil
}

// sameOrigin checks a request that changes something against cross-site forgery: its origin, and the
// CSRF value only a page of this origin can read.
func (g sessionGate) sameOrigin(w http.ResponseWriter, r *http.Request, s auth.Session) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return true
	}
	if g.origin.Check(r) == nil && s.ChecksCSRF(r.Header.Get(csrfHeader)) {
		return true
	}
	writeProblem(w, r, problem.New(problem.Forbidden, "The request lacks the session's CSRF token or comes from another site."))
	return false
}

func (g sessionGate) serveSession(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		g.signIn(w, r)
	case http.MethodGet, http.MethodHead:
		if session, ok := g.require(w, r); ok {
			writeJSON(w, g.viewOf(session))
		}
	case http.MethodDelete:
		g.signOut(w, r)
	default:
		writeProblem(w, r, problem.New(problem.NotFound, "No such route."))
	}
}

// require is resume for a route that needs a session.
func (g sessionGate) require(w http.ResponseWriter, r *http.Request) (auth.Session, bool) {
	if cookieOf(r) == "" {
		writeProblem(w, r, problem.New(problem.Unauthenticated, ""))
		return auth.Session{}, false
	}
	return g.resume(w, r)
}

func (g sessionGate) signIn(w http.ResponseWriter, r *http.Request) {
	// A form on another site can send neither this content type without a preflight nor this origin.
	if g.origin.Check(r) != nil || r.Header.Get("Content-Type") != "application/json" {
		writeProblem(w, r, problem.New(problem.Forbidden, "Sign in from the admin."))
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSignInBody)).Decode(&body) != nil {
		writeProblem(w, r, problem.New(problem.MalformedRequest, `Send {"token": "…"}.`))
		return
	}
	secret, session, err := g.sessions.SignIn(auth.WithUserAgent(r.Context(), r.UserAgent()), body.Token, auth.RemoteAddr(r))
	var limited auth.RateLimitError
	var challenged auth.ChallengeError
	switch {
	case errors.As(err, &challenged):
		writeJSON(w, map[string]string{"challenge": challenged.Challenge}) // no cookie yet
	case errors.As(err, &limited):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(limited.RetryAfter.Seconds()))))
		writeProblem(w, r, problem.New(problem.RateLimited, "Too many failed sign-ins. Try again later."))
	case errors.Is(err, auth.ErrInvalidToken):
		writeProblem(w, r, problem.New(problem.Unauthenticated, "This token does not open the admin."))
	case err != nil:
		writeProblem(w, r, err)
	default:
		http.SetCookie(w, cookie(secret, int(time.Until(session.ExpiresAt).Seconds())))
		writeJSON(w, g.viewOf(session))
	}
}

func (g sessionGate) signOut(w http.ResponseWriter, r *http.Request) {
	session, ok := g.require(w, r)
	if !ok || !g.sameOrigin(w, r, session) {
		return
	}
	if err := g.sessions.SignOut(r.Context(), cookieOf(r), session); err != nil {
		writeProblem(w, r, err)
		return
	}
	clearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func cookieOf(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func cookie(value string, maxAge int) *http.Cookie { return auth.Cookie(value, maxAge) }

func clearCookie(w http.ResponseWriter) { http.SetCookie(w, cookie("", -1)) }

func writeJSON(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

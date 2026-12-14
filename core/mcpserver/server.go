// Package mcpserver is the MCP server of Rubrel (F-IA-03, ADR 0020, ADR 0045), over Streamable HTTP and
// stateless. It is the only package that imports the MCP SDK, and it declares no tool: they are the
// capabilities of the registry that are exposed to MCP (ADR 0014), filtered by what the caller's token
// permits.
//
// Every request carries an API token: there is no anonymous or open mode. A tool call is limited per
// token and written to the audit log, a write before it runs and after it.
package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/problem"
)

// Path is where the server is mounted.
const Path = "/mcp"

// maxBodyBytes bounds a request: an entry of the largest size a person writes fits many times over.
const maxBodyBytes = 1 << 20

// Tokens authenticates a presented token; auth.Service implements it.
type Tokens interface {
	Authenticate(ctx context.Context, raw string, from netip.Addr) (*auth.Principal, error)
}

// Recorder appends to the audit log.
type Recorder interface {
	Record(ctx context.Context, e audit.Event) error
}

// Capabilities returns the registry the tools are generated from, as it now is.
type Capabilities interface {
	Registry(ctx context.Context) (*capability.Registry, error)
}

// Config is what the server needs.
type Config struct {
	Tokens       Tokens
	Audit        Recorder
	Capabilities Capabilities
	// AllowedOrigins are the web origins that may call the server, such as https://app.example. A
	// request with any other Origin header is refused; a client that is not a browser sends none.
	AllowedOrigins []string
	Limits         Limits
	Version        string
}

type server struct {
	Config
	addresses *buckets
	calls     *buckets
	refused   *lockout
}

// New returns the handler of the MCP endpoint. Behind a proxy, every client shares the proxy's address
// and therefore its request limit.
func New(cfg Config) http.Handler {
	return newServer(cfg, time.Now)
}

func newServer(cfg Config, now func() time.Time) *server {
	limits := cfg.Limits.withDefaults()
	return &server{
		Config:    cfg,
		addresses: newBuckets(limits.AddressPerMinute, limits.AddressBurst, now),
		calls:     newBuckets(limits.CallsPerMinute, limits.CallsBurst, now),
		refused:   &lockout{failures: limits.Failures, now: now, of: table[offender]{}},
	}
}

// ServeHTTP checks, in order: the origin, the limits of the address, the token, then hands the request
// to the SDK with a server holding the tools of this caller.
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.originAllowed(r) {
		refuse(w, r, problem.New(problem.Forbidden, "This origin may not call the MCP server."))
		return
	}
	from := auth.RemoteAddr(r)
	key := addressKey(from)
	if wait := max(s.refused.remaining(key), s.addresses.take(key)); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		refuse(w, r, problem.New(problem.RateLimited, "Too many requests from this address."))
		return
	}
	principal, ok := s.authenticate(w, r, from, key)
	if !ok {
		return
	}
	registry, err := s.Capabilities.Registry(r.Context())
	if err != nil {
		refuse(w, r, err)
		return
	}
	session := &session{server: s, principal: principal, registry: registry, from: from, requestID: audit.RequestID(r.Context())}
	s.streamable(session.sdkServer()).ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), principal)))
}

func (s *server) originAllowed(r *http.Request) bool {
	for _, origin := range r.Header.Values("Origin") {
		if !slices.Contains(s.AllowedOrigins, origin) {
			return false
		}
	}
	return true
}

// authenticate accepts personal and agent tokens. A public read token is for published content, which
// the tools cannot yet tell apart from drafts.
func (s *server) authenticate(w http.ResponseWriter, r *http.Request, from netip.Addr, key string) (*auth.Principal, bool) {
	scheme, raw, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(raw) == "" {
		w.Header().Set("WWW-Authenticate", "Bearer")
		refuse(w, r, problem.New(problem.Unauthenticated, "Send an API token: Authorization: Bearer <token>."))
		return nil, false
	}
	principal, err := s.Tokens.Authenticate(r.Context(), strings.TrimSpace(raw), from)
	switch {
	case errors.Is(err, auth.ErrInvalidToken):
		// A loopback address is a proxy on this host as often as a person: locking it out would let one
		// wrong token shut every client out. Tokens are 256 random bits, and the request limit still applies.
		if !from.IsLoopback() {
			s.refused.fail(key)
		}
		slog.WarnContext(r.Context(), "MCP request with a refused token", "request_id", audit.RequestID(r.Context()))
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		refuse(w, r, problem.New(problem.Unauthenticated, ""))
	case err != nil:
		refuse(w, r, err)
	case principal.PublishedOnly():
		refuse(w, r, problem.New(problem.Forbidden, "A public read token cannot use the MCP server."))
	default:
		return principal, true
	}
	return nil, false
}

// streamable serves one request statelessly (ADR 0020): no session outlives it.
func (s *server) streamable(one *mcp.Server) http.Handler {
	return mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return one },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxBodyBytes, PropagateRequestCancellation: true},
	)
}

// refuse answers a request the SDK never sees with a problem of ADR 0011.
func refuse(w http.ResponseWriter, r *http.Request, err error) {
	p := problem.From(err)
	p.RequestID, p.Instance = audit.RequestID(r.Context()), Path
	if p.Status >= http.StatusInternalServerError {
		slog.ErrorContext(r.Context(), "unexpected error", "request_id", p.RequestID, "error", err)
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

// toolAuthorizer is what a token may do through MCP: no more than through the API, and less where the
// rule cannot be checked.
type toolAuthorizer struct{ principal *auth.Principal }

// Authorize implements capability.Authorizer.
func (a toolAuthorizer) Authorize(_ context.Context, p capability.Permission) error {
	// ADR 0013 bars MCP from these, whatever the token's owner holds.
	if p.ForbiddenToTokens() {
		return capability.ErrForbidden
	}
	scope, ok := a.principal.Scope(p)
	// Entries have no author yet, so an own scope cannot be checked on an existing one: refused.
	if !ok || (scope == permission.Own && p.Action != capability.Create) {
		return capability.ErrForbidden
	}
	return nil
}

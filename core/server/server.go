// Package server assembles the HTTP server: the areas of the site and the middleware every request goes
// through, on the application that core/foundation builds with Laravel Go (ADR 0001, 0059). The handlers
// are plain net/http; the seams below are where authentication (ADR 0013) plugs in.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/api/humaapi"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/embeds"
	"github.com/rubrel/rubrel/core/extension"
	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/render/pagecache"
	"github.com/rubrel/rubrel/core/search"
	"github.com/rubrel/rubrel/core/seo"
	"github.com/rubrel/rubrel/core/styles"
)

// Config is what the server needs.
type Config struct {
	Content *content.Service
	// Authenticate puts the actor of a request in its context; nil means no authentication yet.
	Authenticate func(http.Handler) http.Handler
	// Authorizer checks the actor's permissions; nil denies every request (ADR 0013).
	Authorizer capability.Authorizer
	// Sessions signs admin users in with a cookie (ADR 0046); nil has no sign-in.
	Sessions *auth.Sessions
	// Accounts serves the account administration (ADR 0052), for sessions only; nil serves none.
	Accounts http.Handler
	// Theme is the name of the active theme, "" without one; the admin's session names it.
	Theme string
	// Styles is the theme's style configuration; when set, writes are checked against it (ADR 0042).
	Styles *styles.Config
	// Site serves the theme's pages on every path outside the API; nil serves no pages (no theme, or
	// a headless one). It sits outside authentication: pages carry no API token.
	Site http.Handler
	// Preview serves /preview/<token>, the draft pages of the device preview (ADR 0041). The token is
	// the only credential: it sits outside authentication, like Site. Previews, when set, mints the
	// links.
	Preview  http.Handler
	Previews api.Previewer
	// Admin serves the admin app at /admin and under it (ADR 0046); nil serves none.
	Admin http.Handler
	// Media is the media library, its uploads and files; nil has none.
	Media *Library
	// MCP serves /mcp (ADR 0045); nil serves none. It authenticates its own requests.
	MCP http.Handler
	// Capabilities is the registry the palette lists and runs; nil leaves its routes out (F-RECH-01).
	Capabilities api.Capabilities
	// SEO serves the settings and redirect routes of the API (ADR 0051); nil leaves them out.
	SEO *seo.Service
	// Embeds serves the providers of embedded videos (ADR 0102); nil leaves them out.
	Embeds *embeds.Service
	// Search answers GET /api/v1/search; nil leaves the route out (ADR 0076).
	Search *search.Service
	// SearchLimit limits how often a client searches, by the API or the page; nil limits nothing.
	SearchLimit *RateLimiter
	// TrustedProxies are the reverse proxies whose X-Forwarded-For is believed (RUBREL_TRUSTED_PROXIES): the
	// address of every limit, lockout and audit entry is then the client's, not the proxy's.
	TrustedProxies TrustedProxies
	// Lifecycle turns /ready to 503 while the instance stops; nil never does.
	Lifecycle *Lifecycle
	// AccessLog writes a structured line per request (path, status, duration, request ID).
	AccessLog bool
	// HTTPS says the site is served over https: responses then ask browsers to keep to it.
	HTTPS bool
	// Checks are the parts of the system other than the API whose health /ready reports, by name:
	// each returns "ok", "degraded" (still serving, with less) or "down".
	Checks map[string]func(context.Context) string
	// Ticks are the work repeated while the process serves (foundation.App.Run).
	Ticks []foundation.Tick
	// Tracing exports spans to a collector (ADR 0087); nil traces nothing.
	Tracing *foundation.Tracing
	// Metrics counts the requests (ADR 0101); nil counts nothing.
	Metrics *Metrics
	// PageCache is the cache of the site's pages, for its counters.
	PageCache interface{ Stats() pagecache.Stats }
	// Extensions are the modules compiled in (ADR 0100); nil has none.
	Extensions *extension.Host
	// ShutdownTimeout bounds how long a tick in progress may take once the server has stopped.
	ShutdownTimeout time.Duration
}

// Handler returns the HTTP handler of the whole server, on the application Application builds. Like
// http.ServeMux, it panics on a route table that cannot be served, which is a programming error.
func Handler(cfg Config) http.Handler {
	app, err := Application(cfg)
	if err != nil {
		panic(err)
	}
	return app
}

// Application builds the server as a Laravel Go application. Every request gets, in order: a request ID,
// panic recovery, security and cache headers, then its area, which authenticates it when it is the API.
func Application(cfg Config) (*foundation.App, error) {
	around := []func(http.Handler) http.Handler{api.WithRequestID}
	if cfg.Metrics != nil {
		around = append(around, cfg.Metrics.around)
	}
	if cfg.AccessLog {
		around = append(around, withAccessLog)
	}
	if cfg.Extensions != nil {
		around = append(around, extension.PerRequest)
	}
	return foundation.New(foundation.Config{
		Routes:          routes(cfg),
		Headers:         securityHeaders(cfg.HTTPS),
		Around:          append(around, recovering),
		Ticks:           cfg.Ticks,
		Tracing:         cfg.Tracing,
		ShutdownTimeout: cfg.ShutdownTimeout,
	})
}

// apiHandler is the API with what guards it: signing in, sessions, tokens, then the routes.
func apiHandler(cfg Config) http.Handler {
	mux := http.NewServeMux()
	options := []api.HandlerOption{api.WithStyles(cfg.Styles)}
	if cfg.Previews != nil {
		options = append(options, api.WithPreviews(cfg.Previews))
	}
	if cfg.Media != nil {
		options = append(options, api.WithMedia(cfg.Media.Service, cfg.Media.Delivery))
		mux.Handle(UploadPath, cfg.Media.Uploads)
	}
	if cfg.SEO != nil {
		options = append(options, api.WithSEO(cfg.SEO))
	}
	if cfg.Embeds != nil {
		options = append(options, api.WithEmbeds(cfg.Embeds))
	}
	if cfg.Capabilities != nil {
		options = append(options, api.WithPalette(cfg.Capabilities))
	}
	if cfg.Search != nil {
		options = append(options, api.WithSearch(cfg.Search))
	}
	humaapi.Mount(mux, api.NewHandlers(cfg.Content, cfg.Authorizer, options...))
	routes := problemsForUnknownRoutes(mux)
	if cfg.Accounts != nil {
		routes = withPrefix(routes, accountshttp.AdminPrefix, cfg.Accounts)
	}
	if cfg.Authenticate != nil {
		routes = cfg.Authenticate(routes)
	}
	if cfg.Sessions != nil {
		routes = withSessions(routes, cfg.Sessions, cfg.Theme, cfg.Media != nil) // ahead of the token middleware
	}
	if cfg.Accounts != nil {
		routes = withPrefix(routes, accountshttp.PublicPrefix, cfg.Accounts) // signing in: ahead of the sessions
	}
	return routes
}

// ready reports whether this instance can serve: 200 with "ok" or "degraded" (cached pages and the
// API still work), 503 when a part is down, or while the instance drains whatever its checks say. A page
// at /ready is not reachable: the path is reserved, and no token is asked for, a load balancer has none.
func ready(lifecycle *Lifecycle, checks map[string]func(context.Context) string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if lifecycle.Draining() {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"draining","checks":{}}`))
			return
		}
		status := "ok"
		results := map[string]string{}
		for name, check := range checks {
			result := check(r.Context())
			results[name] = result
			switch {
			case result == "down" || (result != "ok" && result != "degraded"):
				status = "down"
			case result == "degraded" && status == "ok":
				status = "degraded"
			}
		}
		code := http.StatusOK
		if status == "down" {
			code = http.StatusServiceUnavailable
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": status, "checks": results})
	})
}

// hsts keeps browsers on https for a year once they have seen the site over it.
const hsts = "max-age=31536000"

// securityHeaders are the headers every response carries. Nothing is cached in a shared layer until the
// cache lot (ADR 0012) can tell public responses from private ones.
func securityHeaders(https bool) http.Header {
	h := http.Header{}
	h.Set("Cache-Control", "private, no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	// The admin frames its own preview, so framing is the site's own, never none.
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=(), payment=(), usb=()")
	if https {
		h.Set("Strict-Transport-Security", hsts)
	}
	return h
}

// problemsForUnknownRoutes answers an unknown path or method with a 404 problem rather than the plain
// text of net/http: ADR 0011 has one error format and no 405.
func problemsForUnknownRoutes(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pattern := mux.Handler(r)
		if pattern == "" {
			writeProblem(w, r, problem.New(problem.NotFound, "No such route."))
			return
		}
		nameRoute(r.Context(), pattern)
		mux.ServeHTTP(w, r)
	})
}

// recovering turns a panic into a 500 problem; the panic is logged, never sent.
func recovering(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v) // the client went away: let net/http abort the response
				}
				writeProblem(w, r, panicError{v})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type panicError struct{ value any }

func (p panicError) Error() string { return fmt.Sprint("panic: ", p.value) }

// writeProblem writes err as a problem; api.Problem logs internal errors with their cause.
func writeProblem(w http.ResponseWriter, r *http.Request, err error) {
	p := api.Problem(r.Context(), err)
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

// Timeouts of the HTTP server: slow clients cannot hold connections open.
const (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 60 * time.Second
	idleTimeout       = 120 * time.Second
	shutdownTimeout   = 15 * time.Second
)

// Serve serves h on the listener until ctx is done, then shuts down gracefully (see WithDrain and
// WithShutdownTimeout).
func Serve(ctx context.Context, listener net.Listener, h http.Handler, options ...ServeOption) error {
	opts := serveOptions{timeout: shutdownTimeout}
	for _, option := range options {
		option(&opts)
	}
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		BaseContext:       func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(listener) }()
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	if err := opts.stop(ctx, srv); err != nil {
		return err
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

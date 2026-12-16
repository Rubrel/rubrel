// Package foundation is Rubrel's application on Laravel Go (ADR 0001, 0059): configuration, routing,
// global middleware and the lifecycle of a long-running process. It is the only package that imports
// go.laravel.com (depguard), so that a change of the framework's API is absorbed here.
//
// Rubrel's handlers stay plain net/http handlers. A route receives the request as the server read it,
// with its own method, path, headers and body: what the framework does in order to route a request
// (trimming a trailing slash, dropping the forwarded headers of an unknown proxy, wrapping the body in a
// size limit) applies to a copy that only its router reads.
package foundation

import (
	"context"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// Route mounts a handler on the router, for a pattern of http.ServeMux, with a method or without:
// "GET /health", "/admin/{path...}". The most specific pattern wins. Beside a subtree "/x/{path...}",
// "/x" needs a route of its own, or the router redirects it.
type Route struct {
	Pattern string
	Handler http.Handler
}

// Config is the application Rubrel builds.
type Config struct {
	// Routes are the areas of the site. Each handler keeps its own timeouts and body limits.
	Routes []Route
	// Headers are set on every response before its handler runs, which may override them.
	Headers http.Header
	// Around wraps the whole application, outermost first. Middleware that must see what a handler writes
	// goes here: the framework's own middleware cannot, for a standard handler.
	Around []func(http.Handler) http.Handler
	// Ticks run while Run does.
	Ticks []Tick
	// Tracing exports spans of requests and ticks (ADR 0087); nil traces nothing.
	Tracing *Tracing
	// ShutdownTimeout bounds how long a tick in progress may take once Run returns (default 30s).
	ShutdownTimeout time.Duration
}

// App is a built application. It serves HTTP, and Run runs a process with it.
type App struct {
	app     *laravel.App
	handler http.Handler
	serving func(context.Context) error
}

// New builds the application, and reports everything that stops it from starting, such as two routes
// that conflict.
func New(cfg Config) (*App, error) {
	a := &App{}
	options := a.options(cfg)
	stopTracing := func() {}
	if cfg.Tracing != nil {
		provider, err := cfg.Tracing.provider()
		if err != nil {
			return nil, err
		}
		options.TracerProvider = provider // Close exports what is left and shuts it down
		stopTracing = func() { _ = provider.Shutdown(context.Background()) }
	}
	app, err := laravel.New(options)
	if err != nil {
		stopTracing() // the framework never took the provider over
		return nil, err
	}
	a.app, a.handler = app, enter(app)
	for i := len(cfg.Around) - 1; i >= 0; i-- {
		a.handler = cfg.Around[i](a.handler)
	}
	return a, nil
}

// ServeHTTP serves a request through the application.
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.handler.ServeHTTP(w, r) }

// Close releases what the framework holds.
func (a *App) Close() error { return a.app.Close() }

// options describes the application to the framework.
func (a *App) options(cfg Config) laravel.Options {
	return laravel.Options{
		Env:       environment(cfg),
		Configure: unmounted,
		Logger:    slog.New(quiet{slog.Default().Handler()}),
		Routes: laravel.Routes{
			// Bare: no prefix and none of the web or API stacks. Sessions, cookies and CSRF are Rubrel's
			// own (ADR 0046), on the handlers that need them.
			Bare: func(router *routing.Router, _ *config.Config) { mount(router, cfg.Routes) },
		},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			// None of the default stack: it trims and rewrites input, lets a form change its method, checks
			// the host against APP_URL and sets headers of its own.
			m.Global = web.Stack{headers(cfg.Headers)}
		},
		Commands: []laravel.Command{&process{app: a}},
		Ticks:    ticks(cfg.Ticks),
	}
}

// unmounted stops the framework serving files of its own: by default it mounts two local folders under
// /storage, patterns that would take the site's pages there and publish whatever the folders hold.
func unmounted(cfg *config.Config, _ *config.Env) {
	for name, disk := range cfg.Filesystems.Disks {
		if local, ok := disk.(config.LocalDisk); ok {
			local.Mount = ""
			cfg.Filesystems.Disks[name] = local
		}
	}
}

// environment is the framework's whole configuration. Rubrel is configured by its own variables
// (RUBREL_*): the framework reads neither the variables of the process nor a file of them, so that nothing
// changes its database, its logs or its traces behind the operator's back.
func environment(cfg Config) *config.Env {
	timeout := cfg.ShutdownTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return config.NewEnv(map[string]string{
		"APP_NAME":                "Rubrel",
		"APP_ENV":                 string(config.Production),
		"SERVER_SHUTDOWN_TIMEOUT": strconv.Itoa(int(math.Ceil(timeout.Seconds()))),
	})
}

// mount registers the routes. The server and the handlers set their own timeouts and limit their own
// bodies (an upload is larger and longer than the framework allows by default), so the router sets none.
func mount(router *routing.Router, routes []Route) {
	unlimited := web.Limits{Body: web.NoLimit, Uploads: web.NoLimit, Fields: web.NoLimit, Files: web.NoLimit}
	for _, route := range routes {
		router.Handle(route.Pattern, asSent(route.Handler)).Timeout(0).Limits(unlimited)
	}
}

// headers is the global middleware that gives every response the headers set.
type headers http.Header

// Handle sets the headers on the response; a standard handler writes after it, and may override them.
func (h headers) Handle(r *web.Request, next web.Next) *web.Response {
	response := next(r)
	for name, values := range h {
		response.Header[name] = values
	}
	return response
}

// quiet drops the framework's debug records. Its request log names the whole path, preview tokens
// included, at that level; Rubrel writes its own access log.
type quiet struct{ slog.Handler }

func (q quiet) Enabled(ctx context.Context, level slog.Level) bool {
	return level > slog.LevelDebug && q.Handler.Enabled(ctx, level)
}

func (q quiet) WithAttrs(attrs []slog.Attr) slog.Handler { return quiet{q.Handler.WithAttrs(attrs)} }

func (q quiet) WithGroup(name string) slog.Handler { return quiet{q.Handler.WithGroup(name)} }

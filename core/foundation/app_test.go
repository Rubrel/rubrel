package foundation_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/foundation"
)

func build(t *testing.T, cfg foundation.Config) *foundation.App {
	t.Helper()
	app, err := foundation.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})
	return app
}

func all(h http.HandlerFunc) []foundation.Route {
	return []foundation.Route{{Pattern: "/{path...}", Handler: h}}
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	return rec
}

// logs collects what is logged while a test runs, at every level.
type logs struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func capture(t *testing.T) *logs {
	t.Helper()
	l, previous := &logs{}, slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(l, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return l
}

func TestHeadersAreSetAndAHandlerMayOverrideThem(t *testing.T) {
	app := build(t, foundation.Config{
		Headers: http.Header{"Cache-Control": {"no-store"}, "X-Frame-Options": {"SAMEORIGIN"}},
		Routes: all(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Cache-Control", "public")
			w.WriteHeader(http.StatusTeapot)
		}),
	})
	rec := get(t, app, "/x")
	if rec.Code != http.StatusTeapot || rec.Header().Get("Cache-Control") != "public" || rec.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	// Nothing else is added: none of the framework's security headers, cookies or CORS answers.
	for name := range rec.Header() {
		if name != "Cache-Control" && name != "X-Frame-Options" && name != "X-Request-Id" {
			t.Errorf("unexpected header %s: %s", name, rec.Header().Get(name))
		}
	}
}

func TestMiddlewareAroundRunsOutermostFirstAndSeesWhatAHandlerWrites(t *testing.T) {
	var order []string
	named := func(name string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				next.ServeHTTP(w, r)
				order = append(order, name+" done")
			})
		}
	}
	app := build(t, foundation.Config{
		Around: []func(http.Handler) http.Handler{named("first"), named("second")},
		Routes: all(func(http.ResponseWriter, *http.Request) { order = append(order, "handler") }),
	})
	get(t, app, "/")
	if got := strings.Join(order, ", "); got != "first, second, handler, second done, first done" {
		t.Fatal(got)
	}
}

func TestTheRequestIDGivenAroundIsTheFrameworksToo(t *testing.T) {
	app := build(t, foundation.Config{
		Around: []func(http.Handler) http.Handler{func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Request-Id", "ours")
				next.ServeHTTP(w, r)
			})
		}},
		Routes: all(func(_ http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Request-Id") != "" {
				t.Error("the request Rubrel reads gained a header")
			}
		}),
	})
	if got := get(t, app, "/").Header().Get("X-Request-Id"); got != "ours" {
		t.Fatalf("X-Request-Id %q", got)
	}
}

func TestAResponseIsStreamedAndItsContextLives(t *testing.T) {
	release := make(chan struct{})
	app := build(t, foundation.Config{Routes: all(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "first\n")
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
		}
		<-release
		if err := r.Context().Err(); err != nil {
			t.Error("the context ended while the handler was writing: ", err)
		}
		_, _ = io.WriteString(w, "second\n")
	})})
	srv := httptest.NewServer(app)
	defer srv.Close()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body := bufio.NewReader(res.Body)
	if line, err := body.ReadString('\n'); line != "first\n" || err != nil {
		t.Fatalf("%q %v: the response is buffered", line, err)
	}
	close(release)
	if line, err := body.ReadString('\n'); line != "second\n" || err != nil {
		t.Fatalf("%q %v", line, err)
	}
}

func TestTheFrameworkDoesNotLogPaths(t *testing.T) {
	l := capture(t)
	app := build(t, foundation.Config{Routes: all(func(http.ResponseWriter, *http.Request) {})})
	get(t, app, "/preview/secret-token")
	if out := l.String(); strings.Contains(out, "secret-token") {
		t.Fatal(out)
	}
}

func TestAConflictingRouteTableIsRefused(t *testing.T) {
	h := http.NotFoundHandler()
	app, err := foundation.New(foundation.Config{Routes: []foundation.Route{{Pattern: "/a", Handler: h}, {Pattern: "/a", Handler: h}}})
	if app != nil || err == nil {
		t.Fatalf("New() = %v, %v", app, err)
	}
}

func TestRunRunsTheTicksBesideTheServerAndWaitsForThem(t *testing.T) {
	capture(t)
	started, finished := make(chan struct{}), false
	app := build(t, foundation.Config{Ticks: []foundation.Tick{{
		Name: "slow", Every: time.Hour, Immediately: true,
		Run: func(context.Context) error {
			close(started)
			time.Sleep(50 * time.Millisecond)
			finished = true
			return nil
		},
	}}})
	err := app.Run(t.Context(), func(context.Context) error {
		<-started
		return nil
	})
	if err != nil || !finished {
		t.Fatalf("Run() = %v, the tick finished: %v", err, finished)
	}
}

func TestRunReturnsWhatServeReturnsAndItsContextEnds(t *testing.T) {
	capture(t)
	failure := errors.New("listener gone")
	app := build(t, foundation.Config{})
	if err := app.Run(t.Context(), func(context.Context) error { return failure }); !errors.Is(err, failure) {
		t.Fatalf("Run() = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := app.Run(ctx, func(ctx context.Context) error {
		<-ctx.Done()
		return nil
	})
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
}

func TestATickPastTheShutdownTimeoutIsCutOffAndSaid(t *testing.T) {
	l := capture(t)
	started := make(chan struct{})
	app := build(t, foundation.Config{ShutdownTimeout: time.Millisecond, Ticks: []foundation.Tick{{
		Name: "stuck", Every: time.Hour, Immediately: true,
		Run: func(ctx context.Context) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		},
	}}})
	err := app.Run(t.Context(), func(context.Context) error {
		<-started
		return nil
	})
	if err != nil || !strings.Contains(l.String(), "level=WARN") {
		t.Fatalf("Run() = %v, logs: %s", err, l)
	}
}

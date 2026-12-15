package server

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Spec: ADR 0083: /health is liveness and checks nothing, /ready is readiness and goes to 503 while the
// instance drains, and a stop signal finishes the requests in flight before it closes anything.

func TestHealthChecksNothingAndAnswersWhileDraining(t *testing.T) {
	life := &Lifecycle{}
	site := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	h := Handler(Config{Site: site, Lifecycle: life, Checks: map[string]func(context.Context) string{"database": func(context.Context) string { return "down" }}})
	if rec := serve(h, http.MethodGet, "/health"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) || rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("/health with a part down = %d %s", rec.Code, rec.Body)
	}
	if rec := serve(h, http.MethodPost, "/health"); rec.Code != http.StatusTeapot {
		t.Errorf("only GET and HEAD: %d", rec.Code)
	}
	if rec := serve(h, http.MethodGet, "/ready"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("/ready with a part down = %d", rec.Code)
	}
	healthy := Handler(Config{Lifecycle: life, Site: site})
	if rec := serve(healthy, http.MethodGet, "/ready"); rec.Code != http.StatusOK {
		t.Fatalf("/ready = %d", rec.Code)
	}
	life.Drain()
	if rec := serve(healthy, http.MethodGet, "/ready"); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"status":"draining"`) {
		t.Errorf("/ready while draining = %d %s", rec.Code, rec.Body)
	}
	if rec := serve(healthy, http.MethodGet, "/health"); rec.Code != http.StatusOK {
		t.Errorf("/health while draining = %d: the instance would be restarted for stopping", rec.Code)
	}
	if rec := serve(healthy, http.MethodGet, "/blog"); rec.Code != http.StatusTeapot {
		t.Errorf("a page while draining = %d: requests that arrive are still served", rec.Code)
	}
	var none *Lifecycle
	if none.Draining() {
		t.Error("no lifecycle drains")
	}
}

func TestAccessLogHasWhatWasAskedAndNotWhoAsked(t *testing.T) {
	var out bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&out, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	h := Handler(Config{AccessLog: true, Site: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fails":
			w.WriteHeader(http.StatusBadGateway)
		case "/missing":
			http.NotFound(w, r)
		default:
			_, _ = io.WriteString(w, "hello")
		}
	})})
	for _, target := range []string{"/page?q=secret-search&token=abc", "/missing", "/fails", "/health", "/ready"} {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		r.RemoteAddr = "203.0.113.9:1000"
		r.Header.Set("User-Agent", "agent-that-identifies")
		h.ServeHTTP(httptest.NewRecorder(), r)
	}
	log := out.String()
	for _, want := range []string{`"level":"INFO","msg":"request"`, `"path":"/page"`, `"status":200`, `"bytes":5`, `"request_id":"`, `"level":"WARN"`, `"level":"ERROR"`, `"duration_ms":`} {
		if !strings.Contains(log, want) {
			t.Errorf("the log lacks %s:\n%s", want, log)
		}
	}
	for _, never := range []string{"secret-search", "abc", "203.0.113.9", "agent-that-identifies", `"/health"`, `"/ready"`} {
		if strings.Contains(log, never) {
			t.Errorf("the log has %s:\n%s", never, log)
		}
	}
	if got := strings.Count(log, "\n"); got != 3 {
		t.Errorf("%d lines, want 3: probes are not logged", got)
	}
	// A handler that never writes is a 200, and the recorder lets the connection be reached.
	rec := &recorder{ResponseWriter: httptest.NewRecorder()}
	if rec.Unwrap() == nil {
		t.Error("no way to the connection")
	}
	silent := Handler(Config{AccessLog: true, Site: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})})
	out.Reset()
	silent.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/quiet", nil))
	if !strings.Contains(out.String(), `"status":200`) {
		t.Errorf("a silent handler: %s", out.String())
	}
}

// A stop signal turns /ready to 503 first, lets the request in flight finish, then returns.
func TestServeDrainsThenFinishesRequestsInFlight(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	life := &Lifecycle{}
	started, release := make(chan struct{}), make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/slow", func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		_, _ = io.WriteString(w, "finished")
	})
	h := Handler(Config{Lifecycle: life, Site: mux})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, listener, h, WithDrain(life, 300*time.Millisecond), WithShutdownTimeout(5*time.Second))
	}()
	base := "http://" + listener.Addr().String()
	client := &http.Client{} // the test's own server on a loopback address
	answer := make(chan string, 1)
	go func() {
		res, err := client.Get(base + "/slow")
		if err != nil {
			answer <- err.Error()
			return
		}
		defer func() { _ = res.Body.Close() }()
		body, _ := io.ReadAll(res.Body)
		answer <- string(body)
	}()
	<-started
	cancel()
	time.Sleep(100 * time.Millisecond) // inside the drain delay: the listener still takes the probe
	res, err := client.Get(base + "/ready")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("/ready while stopping = %d, want 503", res.StatusCode)
	}
	select {
	case err := <-done:
		t.Fatalf("Serve() returned (%v) with a request in flight", err)
	case <-time.After(500 * time.Millisecond):
	}
	close(release)
	if got := <-answer; got != "finished" {
		t.Fatalf("the request in flight got %q", got)
	}
	if err := <-done; err != nil {
		t.Fatalf("Serve() = %v", err)
	}
}

// A request that never ends does not keep the process: its connection is closed at the timeout.
func TestServeClosesWhatOutlivesTheShutdownTimeout(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	stuck := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, listener, stuck, WithShutdownTimeout(200*time.Millisecond)) }()
	go func() {
		client := &http.Client{} // the test's own server on a loopback address
		if res, err := client.Get("http://" + listener.Addr().String() + "/"); err == nil {
			_ = res.Body.Close()
		}
	}()
	<-started
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve() = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve() waits for a request that never ends")
	}
}

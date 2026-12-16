package foundation_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/outbound"
)

// exports receives what an application sends to its collector, and serves the application's requests.
func exports(t *testing.T, routes []foundation.Route, targets ...string) string {
	t.Helper()
	var mu sync.Mutex
	var got strings.Builder
	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		got.Write(body)
	}))
	t.Cleanup(collector.Close)
	u, err := url.Parse(collector.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	policy := outbound.Policy{Ports: []int{port}, Networks: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}}
	app, err := foundation.New(foundation.Config{Routes: routes, Tracing: &foundation.Tracing{
		Endpoint: collector.URL + "/v1/traces", Client: outbound.New(outbound.Traces(policy)),
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range targets {
		get(t, app, target)
	}
	if err := app.Close(); err != nil { // exports what is left
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	return got.String()
}

// ADR 0087: a span is named by the pattern a handler matched, never by the path; probes are left out.
func TestASpanIsNamedByItsRouteAndProbesAreLeftOut(t *testing.T) {
	named := func(pattern string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			foundation.NameRoute(r.Context(), pattern)
			w.WriteHeader(http.StatusInternalServerError)
		})
	}
	sent := exports(t, []foundation.Route{
		{Pattern: "GET /health", Handler: named("GET /never")},
		{Pattern: "/things/{path...}", Handler: named("GET /things/{id}")},
		{Pattern: "/any/{path...}", Handler: named("/any/{id}")},
	}, "/things/hidden", "/any/hidden", "/health")
	for _, want := range []string{"GET /things/{id}", "GET /any/{id}"} {
		if !strings.Contains(sent, want) {
			t.Errorf("%q was not exported", want)
		}
	}
	for _, never := range []string{"hidden", "url.path", "GET /never", "/health"} {
		if strings.Contains(sent, never) {
			t.Errorf("%q was exported", never)
		}
	}
	if sent := exports(t, []foundation.Route{{Pattern: "GET /health", Handler: named("GET /never")}}, "/health"); sent != "" {
		t.Errorf("a probe alone was exported: %q", sent)
	}
}

// An application that cannot start stops the tracer it had built.
func TestAnApplicationThatCannotStartWithTracingIsRefused(t *testing.T) {
	app, err := foundation.New(foundation.Config{Tracing: &foundation.Tracing{
		Endpoint: "https://collector.example/v1/traces", Client: outbound.New(outbound.Policy{}),
	}, Routes: []foundation.Route{{Pattern: "/a", Handler: http.NotFoundHandler()}, {Pattern: "/a", Handler: http.NotFoundHandler()}}})
	if app != nil || err == nil {
		t.Fatalf("New() = %v, %v", app, err)
	}
}

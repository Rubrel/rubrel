package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/outbound"
)

// collector receives what a server exports. Strings are written as they are in the protocol's encoding,
// so what left can be read in the bytes.
type collector struct {
	*httptest.Server
	mu      sync.Mutex
	got     strings.Builder
	headers []http.Header
}

func newCollector(t *testing.T) *collector {
	c := &collector{}
	c.Server = httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		c.mu.Lock()
		defer c.mu.Unlock()
		c.got.Write(body)
		c.headers = append(c.headers, r.Header.Clone())
	}))
	t.Cleanup(c.Close)
	return c
}

func (c *collector) received() (string, []http.Header) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.got.String(), c.headers
}

// tracing sends to this collector through the guard, under a policy that allows it or under the strict one.
func (c *collector) tracing(t *testing.T, allowed bool) *foundation.Tracing {
	u, err := url.Parse(c.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	var p outbound.Policy
	if allowed {
		p = outbound.Policy{Ports: []int{port}, Networks: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}}
	}
	return &foundation.Tracing{Endpoint: c.URL + "/v1/traces", Client: outbound.New(outbound.Traces(p))}
}

// The traceparent a visitor sends, and the trace ID it names.
const (
	visitorParent = "00-0123456789abcdef0123456789abcdef-0123456789abcdef-00"
	visitorTrace  = "\x01\x23\x45\x67\x89\xab\xcd\xef\x01\x23\x45\x67\x89\xab\xcd\xef"
)

// traced runs a server with a preview, a site, the API and a tick that fails, sends it requests that carry
// what must not leave, and closes it, which exports what is left.
func traced(t *testing.T, tracing *foundation.Tracing) {
	ticked := make(chan struct{})
	nothing := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	app, err := Application(Config{
		Site: nothing, Preview: nothing, Tracing: tracing,
		Ticks: []foundation.Tick{{Name: "publish-due", Every: time.Hour, Immediately: true, Run: func(context.Context) error {
			defer close(ticked)
			return errors.New("no account for someone@example.com")
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	err = app.Run(t.Context(), func(context.Context) error {
		<-ticked
		for _, target := range []string{"/preview/hidden-preview-token", "/search?q=hiddenword", "/people/hidden-person",
			"/api/v1/search?q=hiddenword", "/api/v1/collections/hidden-handle", "/health", "/ready"} {
			serve(app, http.MethodGet, target, "Authorization", "Bearer hidden-bearer", "User-Agent", "hidden-agent",
				"Traceparent", visitorParent, "Tracestate", "vendor=hidden-state")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}
}

// ADR 0087: spans name what was asked by its route and say how it ended; no token, search word, path,
// header or message of an error goes with them, and no OTEL_* variable changes what is sent.
func TestSpansCarryNoTokenNoWordAndNoPersonalData(t *testing.T) {
	for name, value := range map[string]string{
		"OTEL_EXPORTER_OTLP_HEADERS": "x-api-key=hidden-env", "OTEL_EXPORTER_OTLP_COMPRESSION": "gzip",
		"OTEL_RESOURCE_ATTRIBUTES": "owner=hidden-resource", "OTEL_SERVICE_NAME": "hidden-service",
		"OTEL_TRACES_SAMPLER": "always_off",
	} {
		t.Setenv(name, value)
	}
	c := newCollector(t)
	traced(t, c.tracing(t, true))
	sent, headers := c.received()
	for _, want := range []string{"rubrel", "publish-due", "GET /preview/{path...}", "/api/v1/collections/{", "http.response.status_code"} {
		if !strings.Contains(sent, want) {
			t.Errorf("%q was not exported", want)
		}
	}
	for _, never := range []string{"hidden", "someone@example.com", "url.path", "/health", "/ready", visitorTrace} {
		if strings.Contains(sent, never) {
			t.Errorf("%q left the server", never)
		}
	}
	for _, h := range headers {
		if h.Get("X-Api-Key") != "" || h.Get("Content-Encoding") != "" {
			t.Errorf("an OTEL_* variable changed the request: %v", h)
		}
	}
}

// Nothing is sent to a collector the operator's policy does not allow, nor anywhere unless configured.
func TestNothingLeavesUnlessConfiguredAndAllowed(t *testing.T) {
	c := newCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", c.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", c.URL+"/v1/traces")
	traced(t, nil)
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	traced(t, c.tracing(t, false))
	if _, headers := c.received(); len(headers) != 0 {
		t.Fatalf("%d exports reached the collector", len(headers))
	}
	out := logged.String()
	if !strings.Contains(out, "traces could not be exported") || strings.Contains(out, c.URL+"/v1/traces") {
		t.Errorf("the refusal is not logged as expected: %s", out)
	}
}

package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/metrics"
)

// Spec: ADR 0101: requests are counted by route, method and class of answer. What a visitor chooses (the path,
// the method, the query) is never a label.
func TestRequestsAreCountedByRoute(t *testing.T) {
	var registry metrics.Registry
	site := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/secret-path":
			w.WriteHeader(http.StatusNotFound)
		case "/broken":
			panic("broken")
		}
	})
	h := Handler(Config{Site: site, Metrics: NewMetrics(&registry)})
	for _, r := range []struct{ method, path string }{
		{"GET", "/"}, {"GET", "/secret-path?q=secret-query"}, {"SECRET", "/"}, {"GET", "/broken"},
		{"GET", "/api/v1/collections/secret-collection"}, {"GET", "/api/v1/secret-route"}, {"GET", "/health"}, {"GET", "/ready"},
	} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(r.method, r.path, nil))
	}
	var b strings.Builder
	if err := registry.Write(t.Context(), &b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`rubrel_http_requests_total{method="GET",route="/{path...}",code="2xx"} 1`,
		`rubrel_http_requests_total{method="GET",route="/{path...}",code="4xx"} 1`,
		`rubrel_http_requests_total{method="GET",route="/{path...}",code="5xx"} 1`,
		`rubrel_http_requests_total{method="other",route="/{path...}",code="2xx"} 1`,
		`route="/api/v1/collections/{collection}",code="4xx"} 1`,
		`rubrel_http_request_duration_seconds_count{method="GET",route="/{path...}"} 3`,
		`route="/{path...}",le="0.05"}`,
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("no %s", want)
		}
	}
	for _, never := range []string{"secret", "SECRET", "health", "ready"} {
		if strings.Contains(b.String(), never) {
			t.Errorf("%q is in the metrics", never)
		}
	}
	if t.Failed() {
		t.Log(b.String())
	}
}

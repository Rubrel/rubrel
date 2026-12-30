package server

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/metrics"
)

// Metrics counts the requests and how long they take (ADR 0101), by the pattern of the route that answered and
// never by the path, which holds what a visitor typed.
type Metrics struct {
	requests metrics.Counter
	duration metrics.Histogram
}

// durationBuckets have a bound at each target of the specification: 50 ms for a cached page, 100 ms for the API,
// 200 ms for a page to render.
var durationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.2, 0.5, 1, 2.5, 10}

// NewMetrics declares the metrics of requests.
func NewMetrics(r *metrics.Registry) *Metrics {
	return &Metrics{
		requests: r.Counter("rubrel_http_requests_total", "Requests answered.", "method", "route", "code"),
		duration: r.Histogram("rubrel_http_request_duration_seconds", "Time to answer a request, body included.", durationBuckets, "method", "route"),
	}
}

type routeKey struct{}

// around measures every request but the probes. The route is told by what serves it, further in.
func (m *Metrics) around(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" || r.URL.Path == "/ready" {
			next.ServeHTTP(w, r)
			return
		}
		start, rec, route := time.Now(), &recorder{ResponseWriter: w}, "none"
		next.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), routeKey{}, &route)))
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		method := knownMethod(r.Method)
		m.requests.Add(1, method, route, strconv.Itoa(rec.status/100)+"xx")
		m.duration.Observe(time.Since(start).Seconds(), method, route)
	})
}

// knownMethod keeps a method somebody made up out of the labels.
func knownMethod(method string) string {
	if slices.Contains([]string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodOptions}, method) {
		return method
	}
	return "other"
}

// nameRoute tells the request's span and its metrics which pattern matched.
func nameRoute(ctx context.Context, pattern string) {
	foundation.NameRoute(ctx, pattern)
	setRoute(ctx, pattern)
}

func setRoute(ctx context.Context, pattern string) {
	if route, ok := ctx.Value(routeKey{}).(*string); ok {
		if _, path, found := strings.Cut(pattern, " "); found {
			pattern = path
		}
		*route = pattern
	}
}

// named gives the requests of an area its pattern, which a router inside it may make more precise.
func named(pattern string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setRoute(r.Context(), pattern)
		h.ServeHTTP(w, r)
	})
}

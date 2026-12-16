package foundation

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// sentKey keeps, in the context, the request as the server read it.
type sentKey struct{}

// enter hands the router a copy of the request whose path it can match: it redirects or refuses a path
// with empty or dot segments, and drops a trailing slash, where Rubrel's areas are told apart by the
// prefix of the path as it was sent.
func enter(app http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		routed := r.Clone(context.WithValue(r.Context(), sentKey{}, r))
		routed.URL = &url.URL{Path: routable(r.URL.Path), RawQuery: r.URL.RawQuery}
		routed.RequestURI = ""
		// A visitor does not choose the trace its request belongs to, nor adds anything to it.
		routed.Header.Del("Traceparent")
		routed.Header.Del("Tracestate")
		// The framework's logs and errors name the request by the ID Rubrel already gave it.
		if id := w.Header().Get("X-Request-Id"); id != "" {
			routed.Header.Set("X-Request-Id", id)
		}
		app.ServeHTTP(w, routed)
	})
}

// routable replaces the empty and dot segments of a path, the last one included, by "_", which no route
// names: the path keeps every prefix it had, and gains none. "//admin" is not "/admin", "/preview/" stays
// under "/preview", "/mcp/" is not "/mcp".
func routable(path string) string {
	path = strings.TrimPrefix(path, "/")
	if path == "" {
		return "/"
	}
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			segments[i] = "_"
		}
	}
	return "/" + strings.Join(segments, "/")
}

// asSent gives a route's handler the request the server read, in the context the framework built for it.
func asSent(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent, _ := r.Context().Value(sentKey{}).(*http.Request)
		next.ServeHTTP(w, sent.WithContext(r.Context()))
	})
}

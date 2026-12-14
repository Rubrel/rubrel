package server

import (
	"net/http"
	"strings"
)

// withPrefix sends the paths under prefix to handler.
func withPrefix(next http.Handler, prefix string, handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, prefix) {
			handler.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

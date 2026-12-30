package metrics

import (
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"
)

// Path is where the metrics are, on the address that serves nothing else.
const Path = "/metrics"

// Handler answers GET /metrics. With a token, only who sends it as a bearer is answered.
func (r *Registry) Handler(token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+Path, func(w http.ResponseWriter, req *http.Request) {
		if token != "" && !holds(req, token) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "a token is needed", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if err := r.Write(req.Context(), w); err != nil {
			slog.Debug("metrics not sent", "error", err)
		}
	})
	return mux
}

// holds compares in constant time, whatever the length of what was sent.
func holds(req *http.Request, token string) bool {
	sent, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
	a, b := sha256.Sum256([]byte(sent)), sha256.Sum256([]byte(token))
	return ok && subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

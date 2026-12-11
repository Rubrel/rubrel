package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"strings"

	"github.com/rubrel/rubrel/core/audit"
)

// Authenticator is the HTTP middleware that authenticates bearer tokens. A request without an
// Authorization header goes on anonymously, and the capability registry then refuses whatever needs a
// permission; a request with an invalid token stops with 401.
type Authenticator struct {
	Tokens *Service
	// ClientAddr returns the caller's address, checked against token networks and recorded in the
	// audit log. The default reads RemoteAddr: behind a proxy, set it from the trusted forwarding header.
	ClientAddr func(*http.Request) netip.Addr
	// OnError writes the response for an authentication failure: errors.Is(err, ErrInvalidToken) for
	// a refused token, any other error for a failure of the store. The default writes RFC 9457
	// Problem Details (ADR 0011).
	OnError func(w http.ResponseWriter, r *http.Request, err error)
}

// Wrap returns next behind the authentication. Handlers read the caller with PrincipalFrom.
func (a Authenticator) Wrap(next http.Handler) http.Handler {
	clientAddr, onError := a.ClientAddr, a.OnError
	if clientAddr == nil {
		clientAddr = RemoteAddr
	}
	if onError == nil {
		onError = WriteProblem
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if header == "" {
			next.ServeHTTP(w, r)
			return
		}
		scheme, raw, _ := strings.Cut(header, " ")
		if !strings.EqualFold(scheme, "Bearer") {
			onError(w, r, ErrInvalidToken)
			return
		}
		p, err := a.Tokens.Authenticate(r.Context(), strings.TrimSpace(raw), clientAddr(r))
		if err != nil {
			onError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
	})
}

// RemoteAddr returns the address of the connection, or the zero address.
func RemoteAddr(r *http.Request) netip.Addr {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	return ap.Addr().Unmap()
}

// problem is the RFC 9457 body of ADR 0011.
type problem struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Code      string `json:"code"`
	RequestID string `json:"request_id,omitempty"`
}

// WriteProblem writes a 401 Problem Details response for a refused token, and a 500 with no detail
// beyond the request ID for any other error (ADR 0011: no leaks).
func WriteProblem(w http.ResponseWriter, r *http.Request, err error) {
	p := problem{Type: "about:blank", Title: "Internal error", Status: http.StatusInternalServerError, Code: "internal_error"}
	if errors.Is(err, ErrInvalidToken) {
		p = problem{Type: "about:blank", Title: "Not authenticated", Status: http.StatusUnauthorized, Code: "invalid_token"}
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
	}
	p.RequestID = audit.RequestID(r.Context())
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

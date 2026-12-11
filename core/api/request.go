// Package api is the public REST API under /api/v1 (ADR 0005, ADR 0011): our handlers and our types.
// It does not import the HTTP framework: core/api/humaapi registers these handlers with Huma, which
// generates the OpenAPI document. Every handler goes through content.Service, never the database.
package api

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"log/slog"
	"net/http"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/problem"
)

type requestKey struct{}

type requestInfo struct {
	id, path string
}

// requestIDs encodes 128 random bits in Crockford's base32: 26 characters, safe in logs and URLs.
var requestIDs = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

// RequestIDHeader carries the request ID in responses.
const RequestIDHeader = "X-Request-Id"

// WithRequestID gives every request an ID, returned in the X-Request-Id header and in problems, and
// written in the logs (ADR 0011). An incoming ID is ignored: clients cannot inject one into the logs.
func WithRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := make([]byte, 16)
		_, _ = rand.Read(raw) // crypto/rand.Read never fails (Go 1.24+)
		info := requestInfo{id: requestIDs.EncodeToString(raw), path: r.URL.Path}
		w.Header().Set(RequestIDHeader, info.id)
		// The audit log repeats the request ID in every event recorded during the request (ADR 0013).
		ctx := audit.WithRequestID(context.WithValue(r.Context(), requestKey{}, info), info.id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequestID returns the ID of the request in ctx, or "".
func RequestID(ctx context.Context) string {
	info, _ := ctx.Value(requestKey{}).(requestInfo)
	return info.id
}

// Problem completes a problem with the request ID and path in ctx. An internal error is logged with
// its cause, which never reaches the client.
func Problem(ctx context.Context, err error) *problem.Problem {
	p := problem.From(err)
	info, _ := ctx.Value(requestKey{}).(requestInfo)
	p.RequestID, p.Instance = info.id, info.path
	if p.Status >= http.StatusInternalServerError {
		slog.ErrorContext(ctx, "unexpected error", "request_id", info.id, "path", info.path, "error", err)
	}
	return p
}

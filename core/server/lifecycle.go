package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/rubrel/rubrel/core/audit"
)

// Lifecycle says whether the instance is still taking requests. An orchestrator asks two questions of a
// process (ADR 0083): is it alive (/health: restart it if not) and may it be sent requests (/ready: not
// while it starts, not while it stops, not while a part it needs is down). On a stop signal the instance
// drains: /ready turns to 503 so that the load balancer takes it out, requests already in flight finish,
// and only then is the listener closed.
type Lifecycle struct{ draining atomic.Bool }

// Drain makes /ready answer 503 from now on.
func (l *Lifecycle) Drain() { l.draining.Store(true) }

// Draining reports whether Drain was called.
func (l *Lifecycle) Draining() bool { return l != nil && l.draining.Load() }

// withHealth answers /health, before authentication and before the site. It is liveness: it checks nothing
// but that the process answers, so that a database that is down does not get the instances restarted in a
// loop, which would not bring it back. It answers while draining too, for the same reason.
func withHealth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// withDraining answers /ready with 503 while the instance drains, whatever its checks say.
func withDraining(next http.Handler, l *Lifecycle) http.Handler {
	if l == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if l.Draining() && r.URL.Path == "/ready" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"draining","checks":{}}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// recorder keeps what a response says, for the access log.
type recorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach the connection (flushing, deadlines).
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// withAccessLog writes one structured line per request: what was asked (the path, never the query, which
// may hold a search or a token), the answer and how long it took. The client's address is not logged: it
// is personal data, and the audit log holds it where it matters. Probes are not logged.
func withAccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" || r.URL.Path == "/ready" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &recorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		slog.LogAttrs(r.Context(), accessLevel(rec.status), "request",
			slog.String("request_id", audit.RequestID(r.Context())), slog.String("method", r.Method), slog.String("path", r.URL.Path),
			slog.Int("status", rec.status), slog.Int64("bytes", rec.bytes), slog.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000))
	})
}

// accessLevel is Info for what worked, Warn for what the client got wrong, Error for what the server did.
func accessLevel(status int) slog.Level {
	switch {
	case status >= 500:
		return slog.LevelError
	case status >= 400:
		return slog.LevelWarn
	}
	return slog.LevelInfo
}

// ServeOption changes how Serve starts and stops.
type ServeOption func(*serveOptions)

type serveOptions struct {
	lifecycle *Lifecycle
	drain     time.Duration
	timeout   time.Duration
}

// WithDrain makes Serve, once told to stop, drain the lifecycle and wait delay before it stops taking
// connections: the time a load balancer needs to see /ready turn to 503.
func WithDrain(l *Lifecycle, delay time.Duration) ServeOption {
	return func(o *serveOptions) { o.lifecycle, o.drain = l, delay }
}

// WithShutdownTimeout bounds how long requests in flight may take to finish (default 15 seconds). Past it
// their connections are closed.
func WithShutdownTimeout(d time.Duration) ServeOption {
	return func(o *serveOptions) { o.timeout = d }
}

// stop drains, then waits for the requests in flight, then closes what is left.
func (o serveOptions) stop(ctx context.Context, srv *http.Server) error {
	slog.Info("stopping: no new requests are asked for, those in flight are finished")
	o.lifecycle.drainFor(o.drain)
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), o.timeout)
	defer cancel()
	err := srv.Shutdown(shutdown)
	if errors.Is(err, context.DeadlineExceeded) {
		slog.Warn("requests still in flight when the shutdown timeout ended: their connections are closed", "timeout", o.timeout.String())
		return srv.Close()
	}
	return err
}

// drainFor flips /ready and waits.
func (l *Lifecycle) drainFor(delay time.Duration) {
	if l == nil {
		return
	}
	l.Drain()
	time.Sleep(delay)
}

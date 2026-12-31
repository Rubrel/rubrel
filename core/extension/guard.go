package extension

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rubrel/rubrel/core/audit"
)

// How long a call into a module may take (ADR 0100). A module cannot raise them.
const (
	listenLimit    = 2 * time.Second
	filterLimit    = 250 * time.Millisecond
	interceptLimit = 2 * time.Second
	actionLimit    = 30 * time.Second
	taskLimit      = 10 * time.Minute
)

const (
	// maxAbandoned is how many calls of one module may still run after the server gave up on them: past
	// it the module is not called, so that a stuck one cannot exhaust the memory.
	maxAbandoned = 8
	// auditEvery spaces the audit lines of one module at one point: a page anyone can load must not fill
	// the log. Every failure is in the server's logs.
	auditEvery   = time.Minute
	auditTimeout = 5 * time.Second
)

// ErrFailed is a module that panicked, ran out of time, returned an unexpected error or was not called
// because it had failed already.
var ErrFailed = errors.New("a module failed")

var (
	errPanic   = errors.New("panic")
	errTimeout = errors.New("timeout")
	errOff     = errors.New("it failed earlier in this request")
	errStuck   = errors.New("too many of its calls never ended")
)

// Recorder appends lines to the audit log.
type Recorder interface {
	Record(ctx context.Context, e audit.Event) error
}

// request remembers which modules failed while one request was served. A nil one remembers nothing.
type request struct {
	mu  sync.Mutex
	off map[*module]bool
}

type requestKey struct{}

// PerRequest is the middleware that keeps a module that failed out of the rest of the request.
func PerRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestKey{}, &request{off: map[*module]bool{}})))
	})
}

func requestOf(ctx context.Context) *request {
	r, _ := ctx.Value(requestKey{}).(*request)
	return r
}

func (r *request) failed(m *module) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.off[m]
}

func (r *request) turnOff(m *module) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.off[m] = true
}

// admit refuses to call a module that failed in this request, or whose calls pile up.
func admit(ctx context.Context, m *module) error {
	switch {
	case requestOf(ctx).failed(m):
		return fmt.Errorf("%w: %s: %w", ErrFailed, m.manifest.ID, errOff)
	case m.abandoned.Load() >= maxAbandoned:
		return fmt.Errorf("%w: %s: %w", ErrFailed, m.manifest.ID, errStuck)
	}
	return nil
}

// running is a call on a goroutine of its own. Exactly one side settles it: the call when it ends, or the
// server when it gives up.
type running struct {
	module  *module
	done    chan error
	settled atomic.Bool
}

// start runs f, turning a panic into an error.
func start(m *module, f func() error) *running {
	r := &running{module: m, done: make(chan error, 1)}
	go func() {
		err := errPanic // what is reported of a goroutine that exits without returning
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("%w: %v\n%s", errPanic, p, debug.Stack())
			}
			r.done <- err
			if r.settled.Swap(true) {
				m.abandoned.Add(-1)
			}
		}()
		err = f()
	}()
	return r
}

// abandon gives up on the call: Go cannot stop it, so it is counted until it ends.
func (r *running) abandon() {
	if !r.settled.Swap(true) {
		r.module.abandoned.Add(1)
	}
}

// call runs a module's code for at most limit. The caller's own cancellation is not the module's failure.
func (h *Host) call(ctx context.Context, m *module, at Capability, limit time.Duration, f func(context.Context) error) error {
	if err := admit(ctx, m); err != nil {
		return err
	}
	bounded, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	r := start(m, func() error { return f(bounded) })
	var err error
	select {
	case err = <-r.done:
	case <-bounded.Done():
		r.abandon()
		err = errTimeout
	}
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil && !errors.Is(err, errPanic):
		return ctx.Err()
	case errors.Is(err, context.DeadlineExceeded):
		err = errTimeout
	}
	return h.failed(ctx, m, at, err)
}

// failed keeps the module out of the rest of the request, logs why, and audits it now and then.
func (h *Host) failed(ctx context.Context, m *module, at Capability, err error) error {
	requestOf(ctx).turnOff(m)
	m.failures.Add(1)
	slog.ErrorContext(ctx, "a module failed", "module", m.manifest.ID, "capability", at.String(),
		"request_id", audit.RequestID(ctx), "error", err)
	reason := "error"
	for _, known := range []error{errPanic, errTimeout} {
		if errors.Is(err, known) {
			reason = known.Error()
		}
	}
	h.audit(ctx, m, at, reason)
	return fmt.Errorf("%w: %s: %s", ErrFailed, m.manifest.ID, reason)
}

// audit writes the line of a failure on a goroutine of its own: an interceptor fails inside a
// transaction, and waiting there for a second connection could exhaust the pool.
func (h *Host) audit(ctx context.Context, m *module, at Capability, reason string) {
	if h.recorder == nil || !h.due(m.manifest.ID+" "+at.String()) {
		return
	}
	e := audit.New(ctx, audit.Actor{Kind: audit.User, ID: "system"}, "extensions.failed", "extensions/"+m.manifest.ID)
	e.Detail, _ = json.Marshal(map[string]string{"capability": at.String(), "reason": reason}) // strings always encode
	h.auditing.Go(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditTimeout)
		defer cancel()
		if err := h.recorder.Record(ctx, e); err != nil {
			slog.ErrorContext(ctx, "the failure of a module is not in the audit log", "module", m.manifest.ID, "error", err)
		}
	})
}

// due tells whether a failure is to be audited: the first, then one each auditEvery.
func (h *Host) due(what string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	if last, ok := h.audited[what]; ok && now.Sub(last) < auditEvery {
		return false
	}
	h.audited[what] = now
	return true
}

// Close waits for the audit lines being written.
func (h *Host) Close() {
	if h != nil {
		h.auditing.Wait()
	}
}

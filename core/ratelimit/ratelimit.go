// Package ratelimit counts what clients do, for the limits of the search, of sign-in and of MCP
// (ADR 0013, ADR 0046, ADR 0076). Its Store has two implementations that behave the same, kept so by one
// contract test: Memory, per instance, and Valkey, shared by every instance of a deployment (ADR 0083).
//
// Keys are chosen by the caller and carry its namespace ("search:", "signin:"), since a shared store has
// one key space.
package ratelimit

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Lockout says when a client that keeps failing is shut out, and for how long: each lockout doubles the
// previous one, up to Max, and a quiet Max forgets them.
type Lockout struct {
	// Failures within Window shut the client out.
	Failures int
	Window   time.Duration
	// First is the length of the first lockout; Max the longest.
	First, Max time.Duration
}

// Store keeps the counts. A non-nil error means the store could not answer: the caller decides whether
// to refuse or to go on (Fallback goes on, with Memory).
type Store interface {
	// Bucket takes one unit from the token bucket of key, which refills perMinute a minute up to burst.
	// When none is left it returns how long until there is one, and takes nothing.
	Bucket(ctx context.Context, key string, perMinute, burst int) (time.Duration, error)
	// Take counts an attempt of key in a fixed window that starts with the first one. When limit
	// attempts are counted already it returns how long until the window ends, and counts nothing.
	Take(ctx context.Context, key string, limit int, window time.Duration) (time.Duration, error)
	// GiveBack uncounts an attempt that succeeded.
	GiveBack(ctx context.Context, key string) error
	// LockedOut returns how long key is still shut out.
	LockedOut(ctx context.Context, key string) (time.Duration, error)
	// Fail counts a failure of key against the policy, which may shut it out.
	Fail(ctx context.Context, key string, policy Lockout) error
	// Ping tells whether the store answers.
	Ping(ctx context.Context) error
}

// Fallback answers from Local when Shared cannot, so that a Valkey that is down never turns the limits
// off, nor shuts everybody out: each instance counts its own again until it is back.
type Fallback struct {
	Shared, Local Store

	mu     sync.Mutex
	warned time.Time
}

// warnEvery spaces the log lines of a store that stays down.
const warnEvery = 30 * time.Second

func (f *Fallback) failed(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if time.Since(f.warned) >= warnEvery {
		f.warned = time.Now()
		slog.Warn("the shared store does not answer: limits are counted by this instance alone", "error", err)
	}
}

func (f *Fallback) Bucket(ctx context.Context, key string, perMinute, burst int) (time.Duration, error) {
	wait, err := f.Shared.Bucket(ctx, key, perMinute, burst)
	if err != nil {
		f.failed(err)
		return f.Local.Bucket(ctx, key, perMinute, burst)
	}
	return wait, nil
}

func (f *Fallback) Take(ctx context.Context, key string, limit int, window time.Duration) (time.Duration, error) {
	wait, err := f.Shared.Take(ctx, key, limit, window)
	if err != nil {
		f.failed(err)
		return f.Local.Take(ctx, key, limit, window)
	}
	return wait, nil
}

func (f *Fallback) GiveBack(ctx context.Context, key string) error {
	if err := f.Shared.GiveBack(ctx, key); err != nil {
		f.failed(err)
		return f.Local.GiveBack(ctx, key)
	}
	return nil
}

func (f *Fallback) LockedOut(ctx context.Context, key string) (time.Duration, error) {
	left, err := f.Shared.LockedOut(ctx, key)
	if err != nil {
		f.failed(err)
		return f.Local.LockedOut(ctx, key)
	}
	return left, nil
}

func (f *Fallback) Fail(ctx context.Context, key string, policy Lockout) error {
	if err := f.Shared.Fail(ctx, key, policy); err != nil {
		f.failed(err)
		return f.Local.Fail(ctx, key, policy)
	}
	return nil
}

// Ping reports the shared store: a deployment that expects one wants to know when it is gone.
func (f *Fallback) Ping(ctx context.Context) error { return f.Shared.Ping(ctx) }

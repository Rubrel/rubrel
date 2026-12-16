package mcpserver

// Rate limits per address and per token, and the progressive lockout of addresses that present refused
// tokens (ADR 0013). They are counted in a ratelimit.Store: in the process, or, when several instances
// run, in the one they share (ADR 0083).

import (
	"context"
	"net/netip"
	"time"

	"github.com/rubrel/rubrel/core/ratelimit"
)

// Limits bounds what one client can ask. A zero field takes its default.
type Limits struct {
	// AddressPerMinute and AddressBurst bound the HTTP requests of one address, before any token is read.
	AddressPerMinute, AddressBurst int
	// CallsPerMinute and CallsBurst bound the tool calls of one token.
	CallsPerMinute, CallsBurst int
	// Failures refused tokens from one address within failureWindow lock it out.
	Failures int
}

func (l Limits) withDefaults() Limits {
	for _, d := range []struct {
		field *int
		value int
	}{
		{&l.AddressPerMinute, 300}, {&l.AddressBurst, 60},
		{&l.CallsPerMinute, 120}, {&l.CallsBurst, 30},
		{&l.Failures, 10},
	} {
		if *d.field <= 0 {
			*d.field = d.value
		}
	}
	return l
}

// The lockout of an address that presents refused tokens: each lockout doubles the previous one.
const (
	failureWindow = 15 * time.Minute
	firstLockout  = time.Minute
	maxLockout    = time.Hour
)

// limiter counts the requests of addresses and the calls of tokens. A store that cannot answer lets the
// request through: Fallback is what keeps a store that is down from being one.
type limiter struct {
	store  ratelimit.Store
	limits Limits
}

// address takes one request of an address; when none is left it returns how long until there is.
func (l limiter) address(ctx context.Context, key string) time.Duration {
	wait, _ := l.store.Bucket(ctx, "mcp:address:"+key, l.limits.AddressPerMinute, l.limits.AddressBurst)
	return wait
}

// call takes one tool call of a token.
func (l limiter) call(ctx context.Context, tokenID string) time.Duration {
	wait, _ := l.store.Bucket(ctx, "mcp:token:"+tokenID, l.limits.CallsPerMinute, l.limits.CallsBurst)
	return wait
}

// lockedOut returns how long an address is still shut out.
func (l limiter) lockedOut(ctx context.Context, key string) time.Duration {
	left, _ := l.store.LockedOut(ctx, "mcp:"+key)
	return left
}

// refused counts a refused token of an address.
func (l limiter) refused(ctx context.Context, key string) {
	_ = l.store.Fail(ctx, "mcp:"+key, ratelimit.Lockout{Failures: l.limits.Failures, Window: failureWindow, First: firstLockout, Max: maxLockout})
}

// addressKey groups an IPv6 client's addresses: one /64 is one client.
func addressKey(a netip.Addr) string {
	if a.Is6() {
		if prefix, err := a.Prefix(64); err == nil {
			return prefix.String()
		}
	}
	return a.String()
}

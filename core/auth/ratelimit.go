package auth

import (
	"context"
	"net/netip"
	"time"

	"github.com/rubrel/rubrel/core/ratelimit"
)

// Failed sign-ins are counted per client network (ADR 0046).
const (
	signInAttempts = 10
	signInWindow   = 15 * time.Minute
)

// attempts counts sign-in attempts per client network in a fixed window, in the store of the instance
// or, when several run, the one they share (ADR 0083).
type attempts struct{ store ratelimit.Store }

// network is what an attempt is counted against: an IPv4 address, or an IPv6 /64, which one client
// usually holds whole.
func network(from netip.Addr) string {
	bits := from.BitLen()
	if from.Is6() {
		bits = 64
	}
	p, _ := from.Prefix(bits) // the zero address gives the zero prefix, counted together
	return "signin:" + p.String()
}

// take counts an attempt before it is checked, so that concurrent guesses cannot slip past. It returns
// how long to wait when the client has none left. A store that cannot answer lets the attempt through:
// Fallback is what keeps a store that is down from being one.
func (a attempts) take(ctx context.Context, from netip.Addr) time.Duration {
	wait, _ := a.store.Take(ctx, network(from), signInAttempts, signInWindow)
	return wait
}

// giveBack uncounts an attempt that succeeded: only failures use up the allowance.
func (a attempts) giveBack(ctx context.Context, from netip.Addr) {
	_ = a.store.GiveBack(ctx, network(from))
}

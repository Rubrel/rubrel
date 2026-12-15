package mcpserver

import (
	"net/netip"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/ratelimit"
)

// Spec: ADR-0013, ADR-0045.

func TestLockoutGrowsAndForgets(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := limiter{store: ratelimit.NewMemory(func() time.Time { return now }), limits: Limits{Failures: 2}}
	ctx := t.Context()
	locked := func(want time.Duration) {
		t.Helper()
		l.refused(ctx, "a")
		l.refused(ctx, "a")
		if got := l.lockedOut(ctx, "a"); got != want {
			t.Fatalf("locked for %v, want %v", got, want)
		}
		now = now.Add(want)
	}
	locked(time.Minute)
	locked(2 * time.Minute)
	locked(4 * time.Minute)
	now = now.Add(2 * time.Hour)
	locked(time.Minute)
	// Failures far apart do not add up.
	l.refused(ctx, "b")
	now = now.Add(failureWindow + time.Second)
	l.refused(ctx, "b")
	if l.lockedOut(ctx, "b") != 0 || l.lockedOut(ctx, "unknown") != 0 {
		t.Fatal("locked out without reason")
	}
}

func TestBucketsRefill(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := limiter{store: ratelimit.NewMemory(func() time.Time { return now }), limits: Limits{}.withDefaults()}
	l.limits.AddressPerMinute, l.limits.AddressBurst = 60, 1
	l.limits.CallsPerMinute, l.limits.CallsBurst = 60, 1
	ctx := t.Context()
	if l.address(ctx, "a") != 0 || l.address(ctx, "a") != time.Second || l.address(ctx, "b") != 0 {
		t.Fatal("one a second, each client its own")
	}
	now = now.Add(time.Second)
	if l.address(ctx, "a") != 0 {
		t.Fatal("the refused unit was not given back")
	}
	if l.call(ctx, "t") != 0 || l.call(ctx, "t") == 0 || l.address(ctx, "t") != 0 {
		t.Fatal("tokens and addresses have budgets of their own")
	}
}

func TestAddressKeyGroupsAnIPv6Network(t *testing.T) {
	a, b := netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("2001:db8::2")
	if addressKey(a) != addressKey(b) || addressKey(netip.MustParseAddr("10.0.0.1")) != "10.0.0.1" {
		t.Fatal(addressKey(a), addressKey(b))
	}
}

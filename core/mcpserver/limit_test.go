package mcpserver

import (
	"net/netip"
	"strconv"
	"testing"
	"time"
)

// Spec: ADR-0013, ADR-0045.

func TestLockoutGrowsAndForgets(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := &lockout{failures: 2, now: func() time.Time { return now }, of: table[offender]{}}
	locked := func(want time.Duration) {
		t.Helper()
		l.fail("a")
		l.fail("a")
		if got := l.remaining("a"); got != want {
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
	l.fail("b")
	now = now.Add(failureWindow + time.Second)
	l.fail("b")
	if l.remaining("b") != 0 || l.remaining("unknown") != 0 {
		t.Fatal("locked out without reason")
	}
}

func TestBucketsRefill(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	b := newBuckets(60, 1, func() time.Time { return now })
	if b.take("a") != 0 || b.take("a") != time.Second || b.take("b") != 0 {
		t.Fatal("one a second, each client its own")
	}
	now = now.Add(time.Second)
	if b.take("a") != 0 {
		t.Fatal("the refused unit was not given back")
	}
}

func TestTableStaysBounded(t *testing.T) {
	states := table[int]{}
	for i := range maxTracked + 5 {
		states.of(strconv.Itoa(i), func() *int { return new(int) })
	}
	if len(states) != maxTracked {
		t.Fatalf("%d clients tracked", len(states))
	}
}

func TestAddressKeyGroupsAnIPv6Network(t *testing.T) {
	a, b := netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("2001:db8::2")
	if addressKey(a) != addressKey(b) || addressKey(netip.MustParseAddr("10.0.0.1")) != "10.0.0.1" {
		t.Fatal(addressKey(a), addressKey(b))
	}
}

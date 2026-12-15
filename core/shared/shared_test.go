package shared_test

import (
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/shared"
	"github.com/rubrel/rubrel/core/shared/sharedtest"
)

// Spec: ADR 0083: an address that is wrong is told at start, without repeating a password.
func TestOpenRefusesWhatIsNotAValkeyAddress(t *testing.T) {
	for _, bad := range []string{"", "nope", "http://example.org", "valkey://", "valkey://user:hunter2@[::1"} {
		_, err := shared.Open(t.Context(), bad)
		if err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("Open(%q) = %v", bad, err)
		}
	}
	if shared.CheckURL("valkeys://valkey.internal:6380/2") != nil || shared.CheckURL("redis://h:1") != nil {
		t.Error("a TLS address, or the redis scheme, is refused")
	}
}

func TestOpenFailsWhenNobodyAnswers(t *testing.T) {
	start := time.Now()
	_, err := shared.Open(t.Context(), "valkey://user:"+"hunter2"+"@127.0.0.1:1")
	if err == nil || strings.Contains(err.Error(), "hunter2") || !strings.Contains(err.Error(), "cannot connect") {
		t.Fatalf("Open() = %v, want a connection failure that does not repeat the password", err)
	}
	if time.Since(start) > 15*time.Second {
		t.Fatal("a missing server holds the start for too long")
	}
}

func TestPing(t *testing.T) {
	conn := sharedtest.Open(t)
	if err := conn.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if err := conn.Ping(t.Context()); err == nil {
		t.Fatal("a closed connection answers")
	}
}

// Package sharedtest gives integration tests a connection to a real Valkey server.
package sharedtest

import (
	"crypto/rand"
	"os"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/shared"
)

// URLEnv names a Valkey server reserved for tests.
const URLEnv = "RUBREL_TEST_VALKEY_URL"

// Open connects to the test server. Without one the test is skipped, except in CI, where a skipped
// integration test would let the gate pass silently.
func Open(t testing.TB) *shared.Conn {
	t.Helper()
	url := os.Getenv(URLEnv)
	if url == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s must be set in CI so that the Valkey integration tests run", URLEnv)
		}
		t.Skipf("%s is not set: skipping the Valkey integration test", URLEnv)
	}
	conn, err := shared.Open(t.Context(), url)
	if err != nil {
		t.Fatalf("connect to %s: %v", URLEnv, err)
	}
	t.Cleanup(conn.Close)
	return conn
}

// Name returns a name no other test uses: keys, tags and prefixes of a shared server must not collide.
func Name() string { return strings.ToLower(rand.Text()) }

// URL returns the address of the test server, for a test that opens its own connection.
func URL(t testing.TB) string {
	t.Helper()
	Open(t) // skips, or fails in CI, when there is no server
	return os.Getenv(URLEnv)
}

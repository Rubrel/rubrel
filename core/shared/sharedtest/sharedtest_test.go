package sharedtest_test

import (
	"testing"

	"github.com/rubrel/rubrel/core/shared/sharedtest"
)

func TestHelpers(t *testing.T) {
	conn := sharedtest.Open(t)
	if err := conn.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
	first, second := sharedtest.Name(), sharedtest.Name()
	if sharedtest.URL(t) == "" || first == second {
		t.Fatal("no address, or names that repeat")
	}
}

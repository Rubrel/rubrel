package foundation_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/foundation"
)

// The error of a command is the caller's to report: the framework adds no line of its own.
func TestExecuteReturnsTheCommandsErrorAndLogsNothing(t *testing.T) {
	l := capture(t)
	failure := errors.New("no such account")
	ran := false
	err := foundation.Execute(t.Context(), foundation.Command{Name: "admin", Description: "x",
		Run: func(context.Context) error { ran = true; return failure }})
	if !ran || err != failure { //nolint:errorlint // the very error, not one that wraps it
		t.Fatalf("Execute() = %v, ran: %v", err, ran)
	}
	if out := l.String(); strings.Contains(out, "no such account") {
		t.Fatalf("the framework logged the error too: %s", out)
	}
	if err := foundation.Execute(t.Context(), foundation.Command{Name: "openapi",
		Run: func(context.Context) error { return nil }}); err != nil {
		t.Fatalf("Execute() = %v", err)
	}
}

func TestExecuteReportsAPanicAndAnUnusableName(t *testing.T) {
	capture(t)
	if err := foundation.Execute(t.Context(), foundation.Command{Name: "admin",
		Run: func(context.Context) error { panic("boom") }}); err == nil {
		t.Fatal("a panicking command succeeded")
	}
	// The name of a built-in command cannot be taken.
	if err := foundation.Execute(t.Context(), foundation.Command{Name: "migrate",
		Run: func(context.Context) error { return nil }}); err == nil {
		t.Fatal("a command took the name of a built-in one")
	}
}

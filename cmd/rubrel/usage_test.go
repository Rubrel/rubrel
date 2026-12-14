package main

import (
	"bytes"
	"strings"
	"testing"
)

// Spec: F-USR-01, ADR-0052: a flag is never taken for an argument. `rubrel admin -h` once created an
// account named "-h" and printed its token. No database is configured here: nothing may reach it.
func TestCommandsShowHelpForFlags(t *testing.T) {
	for _, args := range [][]string{
		{"-h"}, {"--help"}, {"help"},
		{"admin", "-h"}, {"admin", "--help"}, {"admin", "a@example.com", "-h"},
		{"recover", "-h"}, {"recover", "--help"},
		{"serve", "-h"}, {"openapi", "--help"},
	} {
		var out bytes.Buffer
		if err := run(t.Context(), args, env(nil), &out); err != nil {
			t.Errorf("rubrel %q = %v", args, err)
		}
		if !strings.HasPrefix(out.String(), "usage: rubrel") {
			t.Errorf("rubrel %q printed %.60q, want the usage", args, out.String())
		}
	}
}

func TestCommandsRefuseWhatTheyCannotRead(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"admin", "-x"}, "unknown flag"},
		{[]string{"admin", "a@example.com", "--force"}, "unknown flag"},
		{[]string{"serve", "--port=80"}, "unknown flag"},
		{[]string{"admin", "nobody"}, "email address"},
		{[]string{"admin", "Ada <a@example.com>"}, "email address"},
		{[]string{"admin", ""}, "email address"},
		{[]string{"recover", "nobody"}, "email address"},
		{[]string{"serve", "now"}, "usage: rubrel"},
		{[]string{"openapi", "extra"}, "usage: rubrel"},
	} {
		var out bytes.Buffer
		err := run(t.Context(), tc.args, env(nil), &out)
		if err == nil || !strings.Contains(err.Error(), tc.want) || out.Len() != 0 {
			t.Errorf("rubrel %q = %v, %q; want an error with %q and no output", tc.args, err, out.String(), tc.want)
		}
	}
}

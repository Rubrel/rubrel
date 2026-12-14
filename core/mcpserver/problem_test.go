package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/problem"
)

// Spec: ADR-0011, ADR-0045: a tool error is the problem the API would answer.
func TestToolProblems(t *testing.T) {
	define := func(permission string) *capability.Capability {
		registry := capability.NewRegistry()
		err := registry.Register(capability.New[struct{}, struct{}]("a.b", permission).Title("t").Description("d").
			Input(`{"type":"object"}`).Output(`{"type":"object"}`).Expose(capability.MCP).
			Handle(func(context.Context, struct{}) (struct{}, error) { return struct{}{}, nil }))
		if err != nil {
			t.Fatal(err)
		}
		c, _ := registry.Lookup("a.b")
		return c
	}
	read, write := define("entries:articles.read"), define("entries:articles.create")
	refused := problem.New(problem.Forbidden, "these fields")
	for name, c := range map[string]struct {
		capability *capability.Capability
		err        error
		code       string
	}{
		"a refused read is not found": {read, capability.ErrForbidden, problem.NotFound},
		"a refused write":             {write, capability.ErrForbidden, problem.Forbidden},
		"a refusal with its detail":   {write, fmt.Errorf("%w: %w", capability.ErrForbidden, refused), problem.Forbidden},
		"bad arguments":               {write, errors.New("x"), problem.Internal},
		"a bare invalid input":        {write, capability.ErrInvalidInput, problem.ValidationFailed},
		"a missing entry":             {read, content.ErrNotFound, problem.NotFound},
	} {
		if got := toProblem(c.capability, c.err); got.Code != c.code {
			t.Errorf("%s: %s, want %s", name, got.Code, c.code)
		}
	}
}

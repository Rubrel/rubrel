//go:build evals

package ai

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/outbound"
)

// TestARealProvider runs the evaluation sets against the provider named in the environment, by hand only
// (harness/evals/README.md): no CI job sets the build tag.
func TestARealProvider(t *testing.T) {
	p := Provider{Kind: Kind(os.Getenv("RUBREL_EVAL_KIND")), BaseURL: os.Getenv("RUBREL_EVAL_URL")}
	policy, err := outbound.PolicyFromEnv(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	sender, _, err := Clients{Secure: outbound.New(outbound.AI(policy)), Local: outbound.New(outbound.LocalAI(policy))}.For(p.BaseURL)
	if err != nil {
		t.Fatal(err)
	}
	var key Key
	if raw := os.Getenv("RUBREL_EVAL_KEY"); raw != "" && secure(p) {
		if key, err = NewKey(raw); err != nil {
			t.Fatal(err)
		}
	}
	client := newClient(p, key, sender)
	for _, c := range evalCases(t) {
		if c.Refused {
			continue // about a recorded answer
		}
		t.Run(c.Name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
			defer cancel()
			if err := c.run(ctx, t, client, Profile{Model: os.Getenv("RUBREL_EVAL_MODEL")}); err != nil {
				t.Error(err)
			}
		})
	}
}

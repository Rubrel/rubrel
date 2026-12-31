package main

import (
	"fmt"

	"github.com/rubrel/rubrel/core/ai"
	aipg "github.com/rubrel/rubrel/core/ai/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/webhooks"
)

// newAI wires the AI providers (ADR 0098). There is none, and nothing is sent, until an administrator adds
// one and consents. Keys are sealed with RUBREL_SECRET_KEY; without it only the operator's keys, from the
// environment, can be used. Requests go out through the guarded client, under the operator's policy.
func newAI(db *database.Pool, getenv func(string) string) (*ai.Runner, error) {
	policy, err := outbound.PolicyFromEnv(getenv)
	if err != nil {
		return nil, err
	}
	store := aipg.New(db)
	service := &ai.Service{Store: store, Clients: ai.Clients{
		Secure: outbound.New(outbound.AI(policy)), Local: outbound.New(outbound.LocalAI(policy)),
	}}
	if service.EnvKeys, err = ai.EnvKeysFrom(getenv); err != nil {
		return nil, err
	}
	if secret := getenv(webhooks.KeyEnv); secret != "" {
		if service.Sealer, err = ai.NewSealer(secret); err != nil {
			return nil, fmt.Errorf("AI providers: %w", err)
		}
	}
	return &ai.Runner{Providers: service, Jobs: store}, nil
}

// aiTicks run the jobs that wait and forget the old ones. Every instance runs them: each job is taken once.
func aiTicks(r *ai.Runner) []foundation.Tick {
	return []foundation.Tick{
		{Name: "ai-jobs", Every: ai.PollInterval, Run: r.Work},
		{Name: "ai-jobs-prune", Every: ai.PruneInterval, Immediately: true, Run: r.Prune},
	}
}

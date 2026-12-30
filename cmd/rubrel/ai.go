package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/rubrel/rubrel/core/ai"
	aipg "github.com/rubrel/rubrel/core/ai/postgres"
	"github.com/rubrel/rubrel/core/assist"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/media/public"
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

// reducedImages gives the AI tasks small copies of the library's images, without the metadata of the files.
type reducedImages struct{ *public.Reducer }

func (r reducedImages) Image(ctx context.Context, id string) (*ai.Image, error) {
	data, err := r.Reduce(ctx, id)
	return &ai.Image{Type: http.DetectContentType(data), Data: data}, err
}

// newAssist wires what people ask of AI in the admin (ADR 0099). The media library joins it once it is open.
func newAssist(r *ai.Runner, entries *content.Service, pages site) *assist.Service {
	return &assist.Service{Tasks: r, Suggestions: r.Jobs, Entries: entries, Text: func(data json.RawMessage) (string, error) {
		writer, err := writerOf(pages)
		if err != nil {
			return "", err
		}
		return writer.Fields(data)
	}}
}

// attachImages lets the tasks about images reach the library.
func attachImages(s *assist.Service, r *ai.Runner, library *media.Service) {
	s.Library, r.Images = library, reducedImages{public.NewReducer(library)}
}

// aiTicks run the jobs that wait and forget the old ones. Every instance runs them: each job is taken once.
func aiTicks(r *ai.Runner) []foundation.Tick {
	return []foundation.Tick{
		{Name: "ai-jobs", Every: ai.PollInterval, Run: r.Work},
		{Name: "ai-jobs-prune", Every: ai.PruneInterval, Immediately: true, Run: r.Prune},
	}
}

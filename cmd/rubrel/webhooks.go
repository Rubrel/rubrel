package main

import (
	"context"
	"time"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/webhooks"
	webhookspg "github.com/rubrel/rubrel/core/webhooks/postgres"
)

// deliveryInterval is how often the queue of webhook deliveries is looked at; a test shortens it.
var deliveryInterval = 5 * time.Second

// webhookParts is what the webhooks need of the rest of the server: the service the admin and the
// events talk to, and the dispatcher that sends.
type webhookParts struct {
	service    *webhooks.Service
	dispatcher *webhooks.Dispatcher
}

// newWebhooks wires the webhooks (ADR 0077). Secrets are sealed with RUBREL_SECRET_KEY; without it the
// admin still lists what exists, but cannot make or rotate a secret and nothing is sent. Requests go
// out through the one guarded client, under the operator's policy from the environment.
func newWebhooks(db *database.Pool, getenv func(string) string) (webhookParts, error) {
	policy, err := outbound.PolicyFromEnv(getenv)
	if err != nil {
		return webhookParts{}, err
	}
	client := outbound.New(outbound.Webhooks(policy))
	store := webhookspg.New(db)
	service := &webhooks.Service{Store: store, URLs: client}
	parts := webhookParts{service: service}
	if key := getenv(webhooks.KeyEnv); key != "" {
		sealer, err := webhooks.NewSealer(key)
		if err != nil {
			return webhookParts{}, err
		}
		service.Sealer = sealer
		_, keep, _ := readRetention(getenv) // checked with the rest of the configuration
		if keep == 0 {
			keep = webhooks.KeepForever
		}
		parts.dispatcher = &webhooks.Dispatcher{Store: store, Sealer: sealer, Sender: client, Retention: keep}
	}
	return parts, nil
}

// start sends the queued deliveries until the returned function is called.
func (p webhookParts) start(ctx context.Context) func() {
	if p.dispatcher == nil {
		return func() {}
	}
	return p.dispatcher.Start(ctx, deliveryInterval)
}

// notifyContent tells the webhooks about a write of the content service.
func (p webhookParts) notifyContent(c content.Change) {
	if n, ok := webhooks.FromChange(c); ok {
		p.service.Notify(n)
	}
}

// notifyAsset tells the webhooks about a write of the media library.
func (p webhookParts) notifyAsset(action, id string) {
	if n, ok := webhooks.FromAsset(action, id); ok {
		p.service.Notify(n)
	}
}

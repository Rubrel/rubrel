package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/seo"
	"github.com/rubrel/rubrel/core/wpimport"
	importpg "github.com/rubrel/rubrel/core/wpimport/postgres"
)

// importDirEnv is where the export files people send wait for their runs; unset, a directory of the
// system's temporary one.
const importDirEnv = "RUBREL_IMPORT_DIR"

// newOutgoing makes the services that send requests to other systems, webhooks, the import and the AI
// providers, all under the operator's outgoing policy.
func newOutgoing(db *database.Pool, getenv func(string) string) (webhookParts, *wpimport.Service, *ai.Service, error) {
	hooks, err := newWebhooks(db, getenv)
	if err != nil {
		return webhookParts{}, nil, nil, err
	}
	imports, err := newImport(db, getenv)
	if err != nil {
		return webhookParts{}, nil, nil, err
	}
	models, err := newAI(db, getenv)
	return hooks, imports, models, err
}

// newImport wires the WordPress import (ADR 0084). Everything it reads from another site goes through
// the one guarded client, under the operator's policy from the environment. The entries, the media library and
// the redirects are attached once the server has them.
func newImport(db *database.Pool, getenv func(string) string) (*wpimport.Service, error) {
	policy, err := outbound.PolicyFromEnv(getenv)
	if err != nil {
		return nil, err
	}
	limits := wpimport.DefaultLimits()
	dir := getenv(importDirEnv)
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "rubrel-import")
	}
	return &wpimport.Service{
		Store:   importpg.New(db),
		Fetch:   outbound.New(outbound.Import(policy, max(limits.MaxMedia, limits.MaxPage))),
		Uploads: &wpimport.Uploads{Dir: dir, Max: limits.MaxFile},
		Limits:  limits,
	}, nil
}

// redirectsOf adapts the SEO service to what the import adds redirects with.
type redirectsOf struct{ service *seo.Service }

func (r redirectsOf) AddRedirect(ctx context.Context, from, to string) error {
	_, err := r.service.AddRedirect(ctx, seo.Redirect{From: from, To: to})
	if errors.Is(err, seo.ErrInvalid) || errors.Is(err, seo.ErrConflict) {
		return errors.Join(wpimport.ErrRedirectRefused, err)
	}
	return err
}

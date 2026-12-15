package main

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/entrylock"
	lockpg "github.com/rubrel/rubrel/core/entrylock/postgres"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/templates"
	templatespg "github.com/rubrel/rubrel/core/templates/postgres"
)

// editingRoutes wires what helps people edit together (ADR 0080): the soft locks of entries, kept in
// the database so that every instance of the server agrees, and the templates new entries start from.
func editingRoutes(db *database.Pool, entries *content.Service) []accountshttp.Extension {
	locks := &entrylock.Service{
		Store: lockpg.New(db),
		// Read with the caller's own permissions, so that an entry they may not read is one that is not there.
		Author: func(ctx context.Context, collection, id string) (string, error) {
			e, err := entries.Entry(ctx, collection, id)
			if errors.Is(err, content.ErrNotFound) {
				err = permission.ErrNotFound
			}
			return e.AuthorID, err
		},
	}
	saved := &templates.Service{
		Store: templatespg.New(db),
		// The entry is read with the caller's own permissions and field rules.
		Entry: func(ctx context.Context, collection, id string) (json.RawMessage, error) {
			e, err := entries.Entry(ctx, collection, id)
			return e.Data, err
		},
	}
	return []accountshttp.Extension{entrylock.Routes(locks), templates.Routes(saved)}
}

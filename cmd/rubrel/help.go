package main

import (
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/help"
	helppg "github.com/rubrel/rubrel/core/help/postgres"
)

// newHelp wires the contextual help (ADR 0079): what the core declares, what the schema says of fields,
// and what the site wrote over both. Modules declare their help on the service's Registry before the
// server starts.
func newHelp(db *database.Pool, contents *content.Service) *help.Service {
	return &help.Service{Registry: help.NewCoreRegistry(), Store: helppg.New(db), Schema: help.FromContent(contents)}
}

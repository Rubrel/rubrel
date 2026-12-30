package main

import (
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/help"
	helppg "github.com/rubrel/rubrel/core/help/postgres"
)

// newHelp wires the contextual help (ADR 0079): what the core declares, what the schema says of fields,
// and what the site wrote over both. The modules that run declare theirs in texts too.
func newHelp(db *database.Pool, contents *content.Service, texts *help.Registry) *help.Service {
	return &help.Service{Registry: texts, Store: helppg.New(db), Schema: help.FromContent(contents)}
}

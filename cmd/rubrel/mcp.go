package main

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/rubrel/rubrel/core/auth"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/blocks"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/entrycapability"
	"github.com/rubrel/rubrel/core/mcpserver"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/ratelimit"
	"github.com/rubrel/rubrel/core/render/markdown"
	"github.com/rubrel/rubrel/core/server"
	"github.com/rubrel/rubrel/core/version"
)

// MCP configuration (ADR 0045, docs/MCP.md).
const (
	// mcpEnv set to "on" serves the MCP server at /mcp. It is off by default: serving it lets the AI
	// clients of token holders read the site's content.
	mcpEnv = "RUBREL_MCP"
	// mcpOriginsEnv lists, comma-separated, the web origins that may call it; none by default.
	mcpOriginsEnv = "RUBREL_MCP_ALLOWED_ORIGINS"
)

// attachCapabilities declares the capabilities of the site's collections, then serves them: to the palette
// (F-RECH-01), and to MCP when it is on.
func attachCapabilities(cfg *server.Config, getenv func(string) string, db *database.Pool, pages site, open bool, limits ratelimit.Store) error {
	catalog, err := newCatalog(cfg, pages)
	if err != nil {
		return err
	}
	cfg.Capabilities = catalog
	return attachMCP(cfg, getenv, db, catalog, open, limits)
}

// attachMCP mounts the MCP server on the server's content, with the API tokens of the database.
func attachMCP(cfg *server.Config, getenv func(string) string, db *database.Pool, catalog *entrycapability.Catalog, open bool, limits ratelimit.Store) error {
	switch getenv(mcpEnv) {
	case "":
		return nil
	case "on":
	default:
		return fmt.Errorf("%s must be empty or on, not %q", mcpEnv, getenv(mcpEnv))
	}
	if open {
		return fmt.Errorf("%s=on needs API tokens: unset %s", mcpEnv, unauthenticatedEnv)
	}
	store := authpg.NewStore(db)
	cfg.MCP = mcpserver.New(mcpserver.Config{
		Tokens:         auth.NewService(store, permission.NewService(store)),
		Audit:          store,
		Capabilities:   catalog,
		AllowedOrigins: splitOrigins(getenv(mcpOriginsEnv)),
		Store:          limits,
		Version:        version.String(),
	})
	slog.Info("serving MCP", "path", mcpserver.Path)
	return nil
}

// newCatalog declares the content capabilities of the site's collections, which the MCP server and the
// palette (F-RECH-01) are generated from (ADR 0014).
func newCatalog(cfg *server.Config, pages site) (*entrycapability.Catalog, error) {
	writer, err := writerOf(pages)
	if err != nil {
		return nil, err
	}
	catalog := &entrycapability.Catalog{Content: cfg.Content, Markdown: *writer, Styles: cfg.Styles, Workflow: cfg.Content, Modules: cfg.Extensions.Actions}
	if cfg.Media != nil {
		catalog.Media = cfg.Media.Service
	}
	return catalog, nil
}

// writerOf writes entries as Markdown: with the theme's blocks, or the core's on a site without a theme.
func writerOf(pages site) (*markdown.Writer, error) {
	if pages.markdown != nil {
		return pages.markdown, nil
	}
	core, err := blocks.Core()
	return &markdown.Writer{Blocks: core}, err
}

func splitOrigins(raw string) []string {
	var out []string
	for _, origin := range strings.Split(raw, ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			out = append(out, origin)
		}
	}
	return out
}

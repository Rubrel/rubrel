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

// attachMCP mounts the MCP server on the server's content, with the API tokens of the database.
func attachMCP(cfg *server.Config, getenv func(string) string, db *database.Pool, pages site, open bool) error {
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
	writer := pages.markdown
	if writer == nil {
		core, err := blocks.Core()
		if err != nil {
			return err
		}
		writer = &markdown.Writer{Blocks: core}
	}
	store := authpg.NewStore(db)
	cfg.MCP = mcpserver.New(mcpserver.Config{
		Tokens:         auth.NewService(store, permission.NewService(store)),
		Audit:          store,
		Capabilities:   &entrycapability.Catalog{Content: cfg.Content, Markdown: *writer, Styles: cfg.Styles, Workflow: cfg.Content},
		AllowedOrigins: splitOrigins(getenv(mcpOriginsEnv)),
		Version:        version.String(),
	})
	slog.Info("serving MCP", "path", mcpserver.Path)
	return nil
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

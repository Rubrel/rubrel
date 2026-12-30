package server

import (
	"net/http"
	"strings"

	"github.com/rubrel/rubrel/core/adminui"
	"github.com/rubrel/rubrel/core/api/humaapi"
	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/mcpserver"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/render"
)

// routes are the areas of the server: which handler answers which paths. Probes and files come before
// authentication, and everything outside the API goes to the site, or without a site to the API, which
// answers 404 problems.
func routes(cfg Config) []foundation.Route {
	// The probes come first: they read neither the client's address nor a token.
	out := []foundation.Route{
		{Pattern: "GET /health", Handler: health()},
		{Pattern: "GET /ready", Handler: ready(cfg.Lifecycle, cfg.Checks)},
	}
	// Every other area reads the client's address as the trusted proxies tell it, and limits searches
	// before anything else runs.
	area := func(pattern string, h http.Handler) {
		h = behindProxies(withRateLimit(h, cfg.SearchLimit), cfg.TrustedProxies)
		if cfg.Metrics != nil {
			h = named(pattern, h)
		}
		out = append(out, foundation.Route{Pattern: pattern, Handler: h})
	}
	// subtree mounts h on everything under prefix, and bare on the prefix alone.
	subtree := func(prefix string, h, bare http.Handler) {
		prefix = strings.TrimSuffix(prefix, "/")
		area(prefix+"/{path...}", h)
		area(prefix, bare)
	}

	api := apiHandler(cfg)
	rest := api
	if cfg.Site != nil {
		rest = cfg.Site
		subtree(humaapi.Prefix, api, api)
	}
	area("/{path...}", rest)
	if cfg.Admin != nil {
		subtree(adminui.Prefix, cfg.Admin, cfg.Admin)
	}
	if cfg.Preview != nil {
		subtree(render.PreviewPrefix, cfg.Preview, rest)
	}
	if cfg.Media != nil {
		subtree(media.PublicPrefix, cfg.Media.Files, rest)
	}
	if cfg.MCP != nil {
		area(mcpserver.Path, cfg.MCP) // it authenticates its own requests
	}
	return out
}

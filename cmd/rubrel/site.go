package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/debug"
)

// Site configuration (rendering plan, milestone 6).
const (
	// themeDirEnv is the folder of the active theme, holding theme.json. Unset, the server serves the
	// API only.
	themeDirEnv = "RUBREL_THEME_DIR"
	// engineEnv set to "debug" renders pages with the debug engine, whatever the theme's engine. It is
	// accepted only in local development (RUBREL_API_UNAUTHENTICATED=allow on a loopback address),
	// where pages are previews: drafts are shown and failures are explained.
	engineEnv = "RUBREL_RENDER_ENGINE"
)

// siteHandler returns the handler of the theme's pages, or nil when no page is served by Rubrel: no
// theme configured, or a headless theme, whose front end serves the pages.
func siteHandler(getenv func(string) string, development bool, contentReader render.Content) (http.Handler, error) {
	dir := getenv(themeDirEnv)
	override := getenv(engineEnv)
	if dir == "" {
		if override != "" {
			return nil, fmt.Errorf("%s needs %s", engineEnv, themeDirEnv)
		}
		return nil, nil
	}
	manifest, err := render.LoadManifest(os.DirFS(dir), "theme.json")
	if err != nil {
		return nil, err
	}
	site := &render.Site{Builder: &render.Builder{Content: contentReader, Manifest: manifest}, Mode: render.Public}
	switch {
	case override == "debug" && development:
		site.Engine, site.Mode = debug.Engine{}, render.Preview
		slog.Warn("pages are rendered by the debug engine, drafts included (" + engineEnv + "=debug)")
	case override != "":
		return nil, fmt.Errorf("%s must be empty, or debug in local development (%s=allow), not %q", engineEnv, unauthenticatedEnv, override)
	case manifest.Engine == render.EngineHeadless:
		slog.Info("headless theme: pages are served by its front end", "theme", manifest.Name)
		return nil, nil
	default:
		return nil, fmt.Errorf("theme %s: the %s engine is not available yet (rendering plan, milestones 8 and 13)", manifest.Name, manifest.Engine)
	}
	return site, nil
}

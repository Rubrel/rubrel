package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path"

	"github.com/rubrel/rubrel/core/blocks"
	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/debug"
	"github.com/rubrel/rubrel/core/render/markdown"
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

// siteHandler returns the handler of the theme's pages, or nil when no theme is configured. A headless
// theme gets a handler that answers Markdown requests only.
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
	writer, err := markdownWriter(dir, manifest)
	if err != nil {
		return nil, err
	}
	site := &render.Site{Builder: &render.Builder{Content: contentReader, Manifest: manifest}, Mode: render.Public, Markdown: writer}
	switch {
	case override == "debug" && development:
		site.Engine, site.Mode = debug.Engine{}, render.Preview
		slog.Warn("pages are rendered by the debug engine, drafts included (" + engineEnv + "=debug)")
	case override != "":
		return nil, fmt.Errorf("%s must be empty, or debug in local development (%s=allow), not %q", engineEnv, unauthenticatedEnv, override)
	case manifest.Engine == render.EngineHeadless:
		// Its front end serves the pages; Rubrel still answers their Markdown (rendering plan, section 4).
		slog.Info("headless theme: pages are served by its front end, Markdown by Rubrel", "theme", manifest.Name)
	default:
		return nil, fmt.Errorf("theme %s: the %s engine is not available yet (rendering plan, milestones 8 and 13)", manifest.Name, manifest.Engine)
	}
	return site, nil
}

// markdownWriter reads the block types of the core and of the theme, for the Markdown of pages.
func markdownWriter(dir string, manifest *render.Manifest) (*markdown.Writer, error) {
	reg, err := blocks.Core()
	if err != nil {
		return nil, err
	}
	if manifest.Blocks != "" {
		if err := reg.Add(os.DirFS(dir), path.Clean(manifest.Blocks)); err != nil {
			return nil, fmt.Errorf("theme %s: %w", manifest.Name, err)
		}
	}
	return &markdown.Writer{Blocks: reg}, nil
}

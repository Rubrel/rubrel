package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rubrel/rubrel/core/blocks"
	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/debug"
	"github.com/rubrel/rubrel/core/render/markdown"
	"github.com/rubrel/rubrel/core/render/pagecache"
	"github.com/rubrel/rubrel/core/render/react"
	"github.com/rubrel/rubrel/core/render/templengine"
	demotempl "github.com/rubrel/rubrel/themes/demo/templ"
)

// Site configuration (rendering plan, milestone 6).
const (
	// themeDirEnv is the folder of the active theme, holding theme.json. Unset, the server serves the
	// API only.
	themeDirEnv = "RUBREL_THEME_DIR"
	// engineEnv set to "debug" renders pages with the debug engine, whatever the theme's engine. It is
	// accepted only in local development (RUBREL_API_UNAUTHENTICATED=allow on a loopback address),
	// where pages are previews: drafts are shown and failures are explained. Set to "templ" it renders
	// the theme with its templ version, when the binary has one (a theme whose manifest says "templ"
	// does so without it).
	engineEnv = "RUBREL_RENDER_ENGINE"
	// nodeEnv is the node binary of a React theme; unset, the first node on PATH is used.
	nodeEnv = "RUBREL_NODE"
	// processesEnv and queueEnv size the pool of Node renderers (defaults 2 and 256).
	processesEnv = "RUBREL_RENDER_PROCESSES"
	queueEnv     = "RUBREL_RENDER_QUEUE"
	// siteURLEnv is the public address of the site, such as https://example.com: canonical addresses,
	// the sitemap and structured data are written with it, never with the request's Host header.
	// Unset, there is no sitemap and no canonical address.
	siteURLEnv = "RUBREL_SITE_URL"
)

// site is what the theme adds to the server: its pages, the health checks of what renders them, and
// the cleanup at shutdown.
type site struct {
	handler http.Handler
	checks  map[string]func(context.Context) string
	close   func()
	// preview serves /preview/<token> and previewer makes the links; run wires the signer and the
	// entry reader in, which only it has.
	preview   *render.PreviewHandler
	previewer *render.Previewer
	// manifest is the theme's theme.json, and siteURL the site's public address.
	manifest *render.Manifest
	siteURL  string
	// pages renders the theme's pages; run wires the redirects and the site's name in.
	pages *render.Site
	// styles is the theme's block style configuration (ADR 0042), nil for a theme without a style file.
	styles *render.Styles
	// theme is the name in the theme's manifest.
	theme string
	// markdown writes block documents with the blocks of the core and of the theme.
	markdown *markdown.Writer
}

// siteHandler returns the theme's pages, or a zero site when no theme is configured. A headless theme
// gets a handler that answers Markdown requests only. A React theme starts its Node renderers here, so
// a theme that cannot render stops the server before it listens.
func siteHandler(ctx context.Context, getenv func(string) string, development bool, contentReader render.Content, cache *pagecache.Cache) (site, error) {
	dir := getenv(themeDirEnv)
	override := getenv(engineEnv)
	if dir == "" {
		if override != "" {
			return site{}, fmt.Errorf("%s needs %s", engineEnv, themeDirEnv)
		}
		return site{}, nil
	}
	manifest, siteURL, err := publishedTheme(dir, getenv(siteURLEnv))
	if err != nil {
		return site{}, err
	}
	writer, err := markdownWriter(dir, manifest)
	if err != nil {
		return site{}, err
	}
	// A style file with a mistake, or a declared file that cannot be served, stops the server before it
	// listens, whatever the engine: the error names the file (ADR 0043, ADR 0047).
	themeStyles, assets, err := themeFiles(dir, manifest)
	if err != nil {
		return site{}, err
	}
	pages := &render.Site{Builder: &render.Builder{Content: contentReader, Manifest: manifest, Styles: themeStyles}, Mode: render.Public, Markdown: writer, Cache: cache}
	pages.Builder.SiteURL = siteURL
	out := site{handler: pages, pages: pages, close: func() {}, styles: themeStyles, theme: manifest.Name, manifest: manifest, siteURL: siteURL}
	out.markdown = writer
	switch {
	case override == "debug" && development:
		pages.Engine, pages.Mode = debug.Engine{}, render.Preview
		slog.Warn("pages are rendered by the debug engine, drafts included (" + engineEnv + "=debug)")
	case override == "templ" || (override == "" && manifest.Engine == render.EngineTempl):
		engine, err := templEngine(manifest)
		if err != nil {
			return site{}, err
		}
		pages.Engine = engine
	case override != "":
		return site{}, fmt.Errorf("%s must be empty, templ, or debug in local development (%s=allow), not %q", engineEnv, unauthenticatedEnv, override)
	case manifest.Engine == render.EngineHeadless:
		// Its front end serves the pages; Rubrel still answers their Markdown (rendering plan, section 4).
		slog.Info("headless theme: pages are served by its front end, Markdown by Rubrel", "theme", manifest.Name)
	case manifest.Engine == render.EngineReact:
		engine, err := startReact(ctx, getenv, dir, manifest)
		if err != nil {
			return site{}, err
		}
		pages.Engine = engine
		out.checks = map[string]func(context.Context) string{"renderer": engine.Ready}
		out.close = func() { _ = engine.Close() }
	default:
		return site{}, fmt.Errorf("theme %s: has the unknown engine %q", manifest.Name, manifest.Engine)
	}
	pages.Builder.Assets = assets
	out.previewer = &render.Previewer{Builder: pages.Builder}
	if pages.Engine != nil {
		// The preview renders drafts: its own site in preview mode, with no cache, on the same engine.
		out.preview = &render.PreviewHandler{Site: &render.Site{Builder: pages.Builder, Engine: pages.Engine, Mode: render.Preview, Markdown: writer}}
	}
	return out, nil
}

// publishedTheme reads the theme's manifest and the public address its pages are published at.
func publishedTheme(dir, address string) (*render.Manifest, string, error) {
	siteURL, err := publicAddress(address)
	if err != nil {
		return nil, "", err
	}
	manifest, err := render.LoadManifest(os.DirFS(dir), "theme.json")
	return manifest, siteURL, err
}

// publicAddress checks the site's public address: an http or https origin, nothing more. It returns
// it without a final slash.
func publicAddress(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%s must be an address such as https://example.com, not %q", siteURLEnv, raw)
	}
	return u.Scheme + "://" + u.Host, nil
}

// themeFiles reads the theme's style file and its declared stylesheets and fonts.
func themeFiles(dir string, manifest *render.Manifest) (*render.Styles, *render.Assets, error) {
	themeStyles, err := render.LoadStyles(os.DirFS(dir), manifest)
	if err != nil {
		return nil, nil, err
	}
	assets, err := themeAssets(dir, manifest)
	return themeStyles, assets, err
}

// themeAssets reads the stylesheets and fonts the theme declares (ADR 0047). The folder is opened as
// a root: not even a symbolic link leads out of it.
func themeAssets(dir string, manifest *render.Manifest) (*render.Assets, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return render.LoadAssets(root.FS(), manifest)
}

// templThemes are the templ themes compiled into the binary, by theme name: a templ theme is Go code,
// not a folder of files (ADR 0007).
var templThemes = map[string]func() templengine.Theme{
	demotempl.Name: demotempl.Theme,
}

// templEngine makes the engine of a theme's compiled-in templ version. The version must be the
// manifest's: a page cache key carries it.
func templEngine(manifest *render.Manifest) (render.Engine, error) {
	theme, ok := templThemes[manifest.Name]
	if !ok {
		return nil, fmt.Errorf("theme %s has no templ version in this binary", manifest.Name)
	}
	t := theme()
	if t.Version != manifest.Version {
		return nil, fmt.Errorf("theme %s: the manifest says version %s, the compiled-in templ theme is %s", manifest.Name, manifest.Version, t.Version)
	}
	return templengine.New(t)
}

// startReact starts the Node renderers of a React theme from its server bundle.
func startReact(ctx context.Context, getenv func(string) string, dir string, manifest *render.Manifest) (*react.Engine, error) {
	bundle := filepath.Join(dir, filepath.FromSlash(manifest.ServerBundle()))
	if _, err := os.Stat(bundle); err != nil {
		return nil, fmt.Errorf("theme %s: server bundle: %w (the theme's toolchain builds it, for the demo theme: npm run build:server)", manifest.Name, err)
	}
	processes, err := intEnv(getenv, processesEnv)
	if err != nil {
		return nil, err
	}
	queue, err := intEnv(getenv, queueEnv)
	if err != nil {
		return nil, err
	}
	node, err := react.FindNode(getenv(nodeEnv))
	if err != nil {
		return nil, fmt.Errorf("theme %s uses the react engine: %w", manifest.Name, err)
	}
	return react.Start(ctx, react.Config{Node: node, Bundle: bundle, Theme: manifest.Ref(), Processes: processes, Queue: queue, Logger: slog.Default()})
}

// intEnv reads an optional positive integer: zero means the default.
func intEnv(getenv func(string) string, name string) (int, error) {
	value := getenv(name)
	if value == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > 1000 {
		return 0, fmt.Errorf("%s must be a number from 1 to 1000, not %q", name, value)
	}
	return n, nil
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

---
name: rubrel-theme
description: Create or change a Rubrel theme, its manifest, page templates, styles, stylesheets and fonts, and serve it with the React or templ engine. Use when a task starts a site's theme, adds a template (home, entry, index, search, 404), changes style tokens or breakpoints, or builds the theme's server bundle.
---

# Create a theme

A theme gives entries their pages, their preview and their blocks in the editor. It is a folder pointed to by
`RUBREL_THEME_DIR`. The reference is `themes/demo` (read `themes/demo/README.md` first) and its sources in
`admin/src/demo-theme/`. Rendering is pure: an engine turns a resolved view into HTML (ADR 0038,
`docs/specs/Rendering.md`).

## Layout

```text
themes/<name>/
  theme.json        manifest: name, version, engine, blocks folder, styles file, stylesheets, fonts, templates
  blocks/*.schema.json
  patterns/*.json
  styles.json       breakpoints, token scales, palette, layout widths, block styles (ADR 0043)
  fonts.css  content.css  theme.css   (no @import: the server refuses it)
  fonts/*.woff2     SIL Open Font License fonts, with their license texts
  generated/styles.css                 generated, never edited
admin/src/<name>-theme/                React components, templates, server entry
```

## Steps

1. Copy `themes/demo` and `admin/src/demo-theme` under the new name; rename in `theme.json`, `server.ts`,
   `index.ts`, `components.ts`, and the paths in `admin/vite.server.config.ts` (its `ssr` entry and `outDir`).
2. `theme.json` declares, per template, the menus and global content to load (`menus`, `globals`: collection
   handles). Templates: `home` renders `/`; `entry` renders a collection's page at its `url_pattern`; `term` or
   `term/<collection>` renders the page of a term with its `list` (`entry` does without it); `index` or
   `index/<collection>` renders a list; `search`; `404`.
3. Write the templates in `admin/src/<name>-theme/templates.tsx` and register them in `server.ts`
   (`templates: { entry: { Body, head } }`). `head` returns the title and metadata. An entry's view has `related`
   when its collection shows related entries (ADR 0093): print those links after the content.
4. Edit `styles.json`, then `go run ./tools/stylesgen -theme themes/<name>`: it reports every error of the file and
   rewrites `generated/styles.css`.
5. Build and serve (Node 26 on `PATH`, see `rubrel-harness`):

   ```sh
   cd admin && npm run build:server        # themes/<name>/server/renderer.cjs, run under node --permission
   RUBREL_THEME_DIR=themes/<name> RUBREL_HTTP_ADDR=127.0.0.1:8094 ./bin/rubrel
   ```

   To see what a template receives, before the engine exists: `RUBREL_RENDER_ENGINE=debug` with
   `RUBREL_API_UNAUTHENTICATED=allow` shows each page's resolved view, drafts included. Do not use that
   variable in production.
6. A theme that must run without Node ships a templ version (`themes/<name>/templ`, ADR 0007) and sets
   `"engine": "templ"`; the React goldens in `testdata/render/golden` are its reference.

## Check

- Public pages: axe and Lighthouse run on the demo theme in `make site-check`. Keep the same bar for yours.
- Tests that read the theme's files assert both sides agree (`admin/src/demo-theme/stylesheets.test.ts`: the
  editor and the site import the same stylesheets).
- The theme kit stays small and free of editor code (`admin/src/theme/budget.test.ts`).

## Do not

- Do not edit `generated/` or `server/` by hand.
- Do not put secrets, tracking or third-party scripts in templates.

# Demo theme

A minimal theme used by the block editor spike (ADR 0037) to prove that a theme can contribute
blocks to the editor without touching the editor package. Each block is one JSON Schema file in
`blocks/`: its props, its inspector form, its validation and its help all derive from that file.

`theme.json` is the theme's manifest (ADR 0038): its engine, its block folder, its style file
(`styles.json`, ADR 0043) and its templates. To see what a template receives before the React engine
exists, serve in local development with `RUBREL_THEME_DIR=themes/demo RUBREL_RENDER_ENGINE=debug
RUBREL_API_UNAUTHENTICATED=allow`: every page then shows its resolved view, drafts included.

## Server bundle (React engine)

`npm run build:server` (in `admin/`) builds `server/renderer.cjs`: Rubrel's renderer and this theme's
components and templates in one self-contained file, without editor code. Rubrel copies it into a
private folder and runs it under `node --permission` (ADR 0039). It is a build output, not committed
(`themes/*/server/` is ignored); `make theme-server` builds it, and the Go tests need it.
Run the demo site with `RUBREL_THEME_DIR=themes/demo`. `RUBREL_NODE`, `RUBREL_RENDER_PROCESSES` and
`RUBREL_RENDER_QUEUE` tune the Node pool.

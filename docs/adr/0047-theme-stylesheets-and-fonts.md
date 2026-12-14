# 0047. A theme declares the stylesheets and fonts of its pages

- Status: Proposed
- Date: 2026-12-14
- Target version: MVP
- Source: `docs/specs/Rendering.md` (section 1, "Go assembles the document: it injects [...] the assets the theme declared"); ADR 0038, ADR 0041, ADR 0042

## Context

The demo theme's `theme.css` reached the editor canvas only. Public pages and the draft preview linked the generated preset stylesheet alone, so theme blocks had no style there and no font was served. ADR 0038 says the theme declares its assets and Go puts them in the document, without saying how.

## Decision

- **Declaration.** `theme.json` lists `stylesheets` (`.css`, linked in that order) and `fonts` (`.woff2`). Nothing else of the theme folder can be requested. The files are read at startup, at most 2 MiB each, from the theme folder opened as a root (no path and no symbolic link leads out of it); a declared file that cannot be served stops the server.
- **URLs.** Every declared file is served from memory at `/_rubrel/theme/assets.<hash>/<declared path>`, where the hash covers all of them. A stylesheet names a font by a relative `url()`, which therefore needs no rewriting, and any change to the theme's files changes every URL. Responses are `public, max-age=31536000, immutable`. A request is an exact lookup in the list; anything else is a 404.
- **CORS.** Those files carry `Access-Control-Allow-Origin: *`. The preview iframe is sandboxed without `allow-same-origin` (ADR 0041), so it fetches fonts from an opaque origin. The files are public and no credentials are involved. The pages' CSP does not change.
- **Cascade.** Go serves each stylesheet inside `@layer rubrel.theme`, the lowest layer of ADR 0042, so block styles, presets and custom values win. `@import`, `@charset` and `@namespace` are invalid there and are refused. The editor takes the same files, scoped under the canvas in its own lowest theme layer (ADR 0041), above the editor's theme-less defaults (`rubrel.basics`).
- **Who links.** Go writes the document head, after the engine has rendered the body, so React and templ pages get the same links and engines never learn the URLs.
- **The content root.** A theme styles the content of a document under `.rubrel-content`: the article of its entry template, and the editor's page. `body` in a theme stylesheet stands for the canvas in the editor.
- **A themed canvas is light.** The theme paints the page whatever the admin's colour scheme, so what the editor draws inside the page keeps the light tokens.

## Consequences

- The canvas, the public page and the device preview take their typography, colours and block layout from the same files.
- The demo theme carries the look of the core blocks. Another theme writes its own; the editor's defaults only cover its canvas, not its public pages.
- The editor loads a theme through its own build (`admin/src/demo-theme`), which imports the files by name. A test fails when they differ from the manifest's.
- A theme whose pages are dark would still have light editor markers in its canvas.
- The editor cannot scope `@font-face`: a theme that declares a family the admin also uses, with other files, would change the admin's own text.
- Column widths, button justification and spacer heights carry the meaning of core blocks, yet live in the demo theme's stylesheet (and in the editor's defaults). A shared stylesheet of core block layout, served for every theme, is still to be decided.

## Alternatives considered

| Option | Why not |
| --- | --- |
| Serve the theme folder | Exposes schemas, patterns and server bundles, and needs path cleaning on every request |
| One hash per file | A stylesheet's `url()` would have to be rewritten to the hashed names |
| Generate `@font-face` rules from font metadata in the manifest | A second generator in TypeScript for the editor; CSS already says it |
| Engines print the links | Two places to keep alike, against ADR 0038 |

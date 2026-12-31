# Rendering: implementation plan for ADR 0007

Status: plan, for review. ADR 0007 is accepted: a site renders with React SSR (the reference engine), with templ (the second engine) or headless, as its theme chooses. This document says how to build it, and lists the milestones in order, one pull request each. Where the plan needs a decision that ADR 0007 does not make, it proposes a new ADR:

| ADR | Decision (proposed) |
| --- | --- |
| [0038](../adr/0038-rendering-interface-pure-engines-over-a-resolved-view.md) | Engines are pure functions of a view resolved by Go; the theme declares its engine; one error and failure model |
| [0039](../adr/0039-react-ssr-in-a-supervised-node-process-over-stdio.md) | React SSR runs in a pool of Node processes supervised by the binary, over stdio, under the Node permission model |
| [0040](../adr/0040-inline-block-props-and-editable-regions.md) | `x-rubrel-inline: "text" \| "rich"` marks props typed in the canvas, rich ones stored as ProseMirror inline JSON; `EditableText` marks where they appear |
| [0041](../adr/0041-theme-blocks-in-the-canvas-device-preview-in-a-sandboxed-iframe.md) | Theme blocks render in the canvas with scoped styles; the device preview is a sandboxed iframe of the real page |

Requirements covered: F-EDIT-02 (page mode with theme blocks), F-EDIT-06 (preview faithful to the theme, at three screen sizes), the "React SSR rendering and headless mode" (MVP) and "Second rendering engine templ" (v1.0) rows of `Vision-and-functional.md`, and the cross-rendering gate of `Harness.md`. Trigger: the editor parity review (PR #32), entry C3 and the two "Later" rows that wait on ADR 0007.

## Where we start

- Entries are typed JSON: fields plus a ProseMirror block tree (ADR 0037), never HTML.
- Each block is a JSON Schema in a registry (`admin/src/editor/schema.ts`, `registry.ts`). Theme blocks come from `themes/<theme>/blocks/*.schema.json`; the demo theme registers a hero from outside the editor package (`admin/src/demo-theme/`).
- `admin/src/editor/server.tsx` already renders a document to React with the theme's components (`renderDocument`, through `@tiptap/static-renderer`) and to Markdown (`toMarkdown`). It runs in Vitest today, not on a server.
- The Go side (`core/content`, `core/api`) stores and serves entries. Nothing in Go renders HTML yet.
- Theme blocks are atoms: the canvas shows a summary, and every text is typed in the inspector (C3).
- The editor work of PRs #21 to #31 (core blocks, inserter and patterns, canvas) is not on `main` yet. The editor milestones below start once it is merged.

## 1. The rendering interface (Go)

Proposed in ADR 0038. In short:

```go
type Engine interface {
	Render(ctx context.Context, v View) (Page, error)
}
```

- **What a renderer receives**: a `View`, everything the page shows, already resolved by Go: the entry with its block tree and resolved references, the menus and globals the template declared, the site settings, the locale, the languages the page can be read in (ADR 0103), the mode (public or preview) and the CSP nonce. It is plain JSON. The renderer never reads the database, the network or the clock.
- **What it returns**: a `Page`, made of a status, a head (title, meta, links, structured data) and the body HTML. Go assembles the document: it injects the nonce, the security headers and the assets the theme declared.
- **Errors**: `ErrNoTemplate`, `ErrUnavailable`, `ErrTimeout`, and `*BlockError` with the block id and type. The handler maps them:

  | Error | Public visitor | Preview (editor) | Log and metric |
  | --- | --- | --- | --- |
  | `ErrNoTemplate` | 500 page rendered by Go | Message naming the missing template | Error |
  | `ErrUnavailable`, `ErrTimeout` | Stale cached copy if any, otherwise 503 with `Retry-After` | "The site renderer is not responding" banner; the canvas keeps working | Error, restart counter |
  | `*BlockError` | 500 page (never a page with a hole in it) | The page with the failing block replaced by a marked placeholder | Error with block id |

- **Caching**: the full-page cache of ADR 0012 sits above `Engine`, keyed by site, locale, variant, theme version and schema version. The view builder records the tags while it loads data, so a block cannot forget one. Engines do not cache.
- **How a theme declares its engine**: in its manifest.

  ```json
  {
    "name": "demo",
    "version": "0.1.0",
    "engine": "react",
    "blocks": "blocks/",
    "templates": {
      "entry/articles": { "include": ["author", "tags"], "menus": ["main"], "globals": ["footer"] },
      "home": { "menus": ["main"] }
    }
  }
  ```

  The theme is a module (Technical.md). Its Go side registers the manifest, its templ components when the engine is templ, or its built server bundle when the engine is React. One theme is active per site.

- **Routing**: a collection's `URLPattern` (`/blog/{slug}`) maps a request to an entry. The template is `entry/<collection>`, with fallbacks (`entry`, then `404`), close to a template hierarchy. The page of a term looks for `term/<collection>`, `entry/<collection>`, `term`, then `entry`; its view also has a `list`, 50 entries a page (`/topics/news/page/2`). On a later page `list.previousUrl` is set: a theme need not repeat the term's content there. A child theme can replace a block's rendering or a template (Technical.md, extensions).
- **Markdown** for `Accept: text/markdown` (ADR 0022) is rendered by Go from the same `View`, whatever the engine, using the blocks' `x-rubrel-markdown` roles. A templ or headless site never needs Node for it.

## 2. The React SSR engine (Node)

Proposed in ADR 0039: the binary supervises a pool of Node processes and talks to them over stdio.

```
request ─▶ Go: route ─▶ page cache ─(miss)─▶ view builder (DB, tags) ─▶ render.Engine
                                                                          │ react
                                                                          ▼
                                     supervisor ─stdin/stdout NDJSON─▶ node --permission …
                                                                       renderer + theme bundle
```

- **Build.** The theme kit builds three entry points from the theme's sources:
  - `server`: one self-contained file holding Rubrel's renderer and the theme's components, embedded in the Go theme module;
  - `editor`: the components and the scoped CSS, loaded by the admin;
  - `client`: optional, for interactive islands on the public site.

  Public pages ship no JavaScript by default. Rendering uses `renderToStaticMarkup` until hydration is wanted: React's `renderToString` inserts `<!-- -->` between adjacent text nodes (checked in the spike), which only hydration needs.
- **Process.** `node --permission --allow-fs-read=<bundle> --disallow-code-generation-from-strings <bundle>`, with an explicit environment. Default spawning would hand every secret of the parent's environment to theme code. The spike ran the real renderer unchanged under these flags.
- **Protocol.** NDJSON: a versioned handshake, then `{"id","view"}` in and `{"id","page"|"error"}` out, one render at a time per process. Standard error carries structured logs.
- **Timeouts.** The request deadline, capped at 1 s by default. Past it, `SIGKILL` (3 ms in the spike), a fresh process, and `ErrTimeout`. The queue in front of the pool is bounded; when it is full the engine answers `ErrUnavailable` at once.
- **Isolation.** The Node permission model, with no flag beyond reading the bundle: no network, no writes, no child processes, no workers, no addons. All of these were refused in the spike. Add to it an empty environment, a private directory and a process per render slot. This is defence in depth for deployed code, not a sandbox for hostile code (ADR 0039).
- **When Node is down**: cached pages keep being served, stale ones included within the hard TTL. Uncached pages get a 503 page rendered by Go. The supervisor restarts processes with backoff, and `/ready` says "degraded". The editor keeps working: its canvas renders in the browser, and only the device preview shows a banner. There is never a silent switch to another engine.

## 3. The editor: same components, preview and in-place editing

Proposed in ADRs 0040 and 0041.

### One component, three places

A theme block's React component is written once and used:

1. by the Node renderer, on the public site;
2. in the editor canvas, as the block's node view;
3. in the inserter, as a pattern preview, scaled down.

The canvas and the inserter render in the browser. They do not need the Node renderer: the parity review's "waits on React SSR" holds only for the device-size preview, which needs the full page in a real viewport.

### Which props are edited in place

A prop marked `x-rubrel-inline` is typed in the canvas, inside the block's rendering, and leaves the inspector. The keyword takes one of two values:

- `"text"`: a string, plain text on one line;
- `"rich"`: text with bold, italic, code and links, stored as ProseMirror inline content (an array of text nodes with marks) and validated by the core schema `urn:rubrel:schema:inline-rich`.

Everything else stays in the inspector: URLs, choices, numbers, booleans. For the demo hero:

| Prop | Today | After |
| --- | --- | --- |
| `headline` | Inspector | In place, `"text"` (`h2`) |
| `intro` | Inspector | In place, `"rich"` (`p`) |
| `ctaLabel` | Inspector | In place, `"text"` (button text) |
| `ctaUrl`, `tone`, `fullWidth` | Inspector | Inspector |

Neither kind allows line breaks or blocks. `maxLength`, `minLength` and `required` apply as the editor types, and in Go. For a rich prop, they count the plain text.

How the rest of the system handles rich props (details in ADR 0040):

- **Validation in Go.** `core/validation` resolves the `inline-rich` schema locally. It checks lengths and link URLs (the `safeUrl` rules, ported to Go) through a custom `x-rubrel-inline` keyword.
- **API and MCP.** Rich values are read and written as the stored JSON, and described by reference in OpenAPI and in the MCP tool schemas.
- **Markdown export.** Inline Markdown, with special characters escaped.
- **Plain text** (search, summaries): the text with the marks dropped.
- **Rendering.** React elements in both engines; never an HTML string.

The decision was taken before anything was in production, so no migration will be needed.

### How a component exposes editable regions

```tsx
import { EditableText, type BlockProps } from "@rubrel/theme";

export function Hero({ attrs }: BlockProps) {
  return (
    <section className="hero" data-tone={String(attrs.tone)}>
      <EditableText prop="headline" as="h2" />
      <EditableText prop="intro" as="p" />
      <a href={safeUrl(attrs.ctaUrl)}>
        <EditableText prop="ctaLabel" as="span" />
      </a>
    </section>
  );
}
```

- `@rubrel/theme` (the theme kit; in the MVP a folder of the admin package, published later) holds a block context, `EditableText` and the types. Its static `EditableText` renders the element with escaped text, or with `strong`, `em`, `code` and `a` elements for a rich value. That is all the server and the public site ever load.
- The editor provides an editing context in its node view. There, `EditableText` renders the same element as an editable region: plain text for `"text"`, a small nested ProseMirror view limited to the four marks for `"rich"`, with the editor's mark shortcuts and selection toolbar. Each region has role `textbox`, an accessible name from the prop's `title`, and a placeholder when empty.
  - The region stops its events from reaching ProseMirror.
  - Every change is a ProseMirror transaction on the node's props, so undo, redo, collaboration and AI provenance (ADR 0024) see an ordinary edit.
  - Enter moves to the next inline prop, then out of the block.
- The editing code sits in the lazy editor chunk (about 138 kB of 150 kB at the ADR 0037 spike, more since). Its size is measured, and the latency gate runs with inline regions in the 200-block page.
- Probing tests render each block and check that every inline prop has exactly one region.
- If the component is missing or throws (an error boundary), the block falls back to today's summary, and its inline props return to the inspector (a rich field for `"rich"`).

### Theme styles in the canvas

The theme kit builds the theme's CSS a second time for the editor: every rule is scoped under `.rubrel-canvas` and placed in a cascade layer below the admin's. Admin styles do not reach into a block's rendering. The canvas stays in the admin document, so the toolbars, drag and drop and the list view of ADR 0037 keep working as they are.

### Device-size preview (F-EDIT-06)

A preview panel shows the draft rendered by the site's engine, in an iframe with one width per breakpoint of the theme (`Block-styles.md`): the usual device width (390, 820 or 1280 px) that falls in the breakpoint's range, or else its start. The panel and the inspector's breakpoint switcher choose the same one:

- The iframe has `sandbox="allow-scripts"` and no `allow-same-origin`.
- The page is reached with a signed preview token scoped to one entry revision, valid for minutes. The endpoint ignores the session cookie, which the browser may still send.
- From 1024 px the preview sits beside the text, with the settings open or not; on smaller screens it covers it. It follows the text, the title and the fields. The page shown stays until the next one has loaded behind it, so a refresh does not flash.
- The page keeps its place from one refresh to the next. The frame's origin is opaque, so the admin cannot read where it is scrolled to: a script of the preview page (`core/render/preview.js`, with the page's nonce) says it with `postMessage`, a number and nothing else, and the next page opens there from its address's fragment (`#rubrel-y=`). The admin listens to the frame on show only. A headless theme's own page may do the same; without it, the page starts at the top.
- The preview refreshes, debounced, after edits. Module scripts in an opaque-origin frame are fetched with CORS, so theme assets need `Access-Control-Allow-Origin` for that endpoint only.

## 4. Headless mode

A theme with `"engine": "headless"`:

- The public routes of entries are not served by Rubrel. The API, MCP, `llms.txt` and the Markdown variant stay available.
- It still contributes block schemas and their React components, so the editor previews and edits theme blocks in place, as with a React theme.
- It declares a preview URL template, such as `https://front.example/api/preview?token={token}&path={path}`. The device preview opens it in the same sandboxed iframe, with the same signed token, which the front end exchanges through the API.
- The `View` types are published as JSON Schema with the TypeScript SDK (`@rubrel/client/view`, generated from the Go types, ADR 0104), so a headless front end can reuse the same block components if it wants.

## 5. The templ engine

- **Walker.** A Go walker turns the block tree into templ components: one `templ.Component` per block type, looked up in the theme's registry, with children rendered recursively. Text is escaped by templ. Rich props use the inline walker that paragraph text uses. Links go through the same `safeUrl` rules, ported to Go and tested on the same cases as the TypeScript version.
- **Typed props.** For each block schema, `go generate` writes a Go struct (`HeroProps`) and a decoder. Templ components receive typed props: code generation, not reflection (Technical.md).
- **Core blocks.** Section, group, columns, table, buttons and the rest get templ versions first, written with agents and accepted only once the cross-rendering tests pass.
- **Editing.** A templ theme still edits in a React canvas: its blocks have a React component too, kept identical to the templ one by the same tests. ADR 0007 already says "one rendering per engine"; see open question 1.

## 6. Cross-rendering tests

- **Corpus.** `testdata/render/`: one JSON `View` per case. Every core block and every theme block appears with representative props and the edge cases: empty optional props, the longest allowed text, non-Latin text, markup in text, rich props with every mark and with unsafe links, nesting at the maximum depth.
- **Goldens.** The React engine renders the corpus to normalized HTML goldens, committed. `make generate` regenerates them, and the `generate-check` gate fails when they are stale. Go tests then render the corpus with templ and compare it to the goldens, so the Go job does not need Node.
- **Normalization.** Applied by a Go function, used on both sides:
  - parse with `golang.org/x/net/html`;
  - drop comments, including React's `<!-- -->` text separators;
  - sort attributes and class tokens;
  - write boolean attributes as their bare name (`hidden=""` and `hidden`);
  - drop the self-closing slash of void elements;
  - collapse whitespace between elements, and decode then re-encode entities canonically.

  A difference is reported as a unified diff of the normalized trees.
- **Markdown.** The same corpus checks the Go Markdown walker against the TypeScript `toMarkdown` until the TypeScript one is retired.

The harness already lists this gate ("Cross-rendering of blocks", identical normalized HTML). Running Node in the `generated` job is a CI change in a protected zone, for Olivier to approve.

## 7. Performance and security budgets

Starting values, to confirm with measurements. Harness gates need Olivier's approval (protected zone).

| Budget | Value | Source and how measured |
| --- | --- | --- |
| Uncached page, server | p95 < 200 ms | NFR; k6. Split: view building ≤ 100 ms, rendering ≤ 50 ms, the rest for the cache, assembly and network |
| React render of the 200-block page | p95 < 50 ms | Spike: p95 2 ms locally with the real renderer. Measured through the real supervisor and the server-only bundle (Apple Silicon, Node 26): p50 1.0 ms, p95 1.1 ms in lite mode (0.3 ms without). A Go test fails the job past the budget; a regression test at 10 % of 0.3 ms would only measure the runner's noise |
| Stdio round trip | p95 < 1 ms for a 200 kB view | Measured: p95 0.36 ms for 200 kB on Apple Silicon; 19 ms in the Go job (race detector, shared runner). The gate is 40 ms |
| Hard render deadline | 1 s, then `SIGKILL` | ADR 0039 |
| Go binary, idle memory | < 150 MB, unchanged, for the binary alone | Existing NFR (footprint) |
| Node renderer, idle memory | ≤ 64 MB per process, so ≤ 128 MB for the default pool of two | The render benchmark gate (milestone 10). The spike measured about 39 MB with React alone, and 145 MB with the whole editor bundled. The server-only bundle (theme components and the static renderer, no editor code) is what makes the budget reachable. Measured after warm-up (500 renders, the 200-block page): with `--lite-mode --max-semi-space-size=2` every process holds about 46 MB (the defaults let the busiest reach 62 MB on macOS and 67 MB on Linux CI). "Idle" means after warm-up, not at startup: at startup even the editor bundle holds only 30 MB |
| Theme kit on the public site | < 1 kB brotli | size-limit |
| Editor chunk | Stays under its 150 kB brotli budget with in-place editing | size-limit (existing) |
| Editor input latency | p95 < 50 ms with inline regions on the 200-block page | Existing Playwright gate |
| Device preview refresh | < 1 s after the last keystroke | Playwright |

Security:

- Theme code is trusted code, installed by the site operator with the project, reviewed with it and never installed or changed from the admin. Untrusted or marketplace themes are ruled out for v1 (decided on 2026-12-11).
- The Node process has no network, no writes, no child processes and no secrets. Its permissions are tested: a test theme that tries each one fails to render.
- React escapes text. The theme kit's lint configuration forbids `dangerouslySetInnerHTML`, and URLs go through `safeUrl` in both engines.
- The device preview runs in an opaque-origin sandbox, with a token scoped to one revision.
- What stays exposed: theme code in the canvas runs in the admin origin (ADR 0041). This is acceptable because themes are trusted. Opening Rubrel to untrusted themes would need the canvas in a sandboxed frame and a stronger runtime, and a new decision.

## 8. Milestones

One pull request each, in order. Milestones 1 to 5 are editor work: they need no server rendering and can start as soon as the editor PRs are merged. Milestones 6 to 10 are the MVP rendering path; 11 to 14 are v1.0, as are the preview (the "Side-by-side live preview" row of `Vision-and-functional.md`) and the templ engine.

| # | Pull request | What the user sees | Depends on |
| --- | --- | --- | --- |
| 1 | Theme kit: block context, static `EditableText`, `BlockProps`; the demo hero rewritten with it; size budget for the kit | Nothing changes for editors; `renderDocument` output is identical (test) | Editor PRs merged |
| 2 | Theme blocks previewed in the canvas: node view renders the theme component with the scoped theme CSS, error boundary falls back to the summary | The hero looks like the hero in the editor instead of a dashed summary | 1 |
| 3 | `x-rubrel-inline: "text"` in the block schema (TypeScript parser, inspector, probing test, Go validator) and plain editable regions; hero headline and button label marked | Headline and button label are typed in place (C3 fixed for plain text) | 2, ADR 0040 |
| 4 | `x-rubrel-inline: "rich"`: the `inline-rich` schema, Go validation keyword, nested ProseMirror region, rich rendering in `EditableText`, Markdown and plain-text export; hero introduction marked | The hero introduction takes bold, italic, code and links, typed in place | 3 |
| 5 | Pattern previews in the inserter, with the same components | The inserter shows what each pattern looks like | 2 |
| 6 | `core/render`: `Engine`, `View`, `Page`, errors; theme manifest; view builder with tags; routing from `URLPattern`; a `debug` engine that prints the view as HTML for developers | A published entry answers at its URL in development, showing its resolved data | ADR 0038 |
| 7 | Markdown rendered in Go for `Accept: text/markdown`, cross-checked against `toMarkdown` | `curl -H 'Accept: text/markdown'` returns the page as Markdown, without Node | 6 |
| 8 | React engine: renderer program, theme kit `server` build, supervisor, NDJSON protocol, permissions, clean environment, deadline and kill, `/ready` | The demo theme's pages are served as real HTML by React SSR | 6, ADR 0039 |
| 9 | Degraded mode and full-page cache: stale copy, 503 page, metrics, restart backoff | With Node stopped, cached pages stay up and others show a clear 503 | 8, page cache (ADR 0012) |
| 10 | Render benchmark and budgets in the harness | Nothing for editors; regressions are caught in CI | 8 |
| 11 | Device preview: preview token, preview endpoint, sandboxed iframe at one width per breakpoint; headless preview URL template | A Preview panel shows the draft at phone, tablet and desktop sizes (F-EDIT-06) | 8, ADR 0041 |
| 12 | Cross-rendering corpus, Go normalizer, React goldens in `generate-check` | Nothing for editors; developers get a diff when an engine drifts | 8 |
| 13 | templ engine: walker, props generated from block schemas, core blocks in templ passing the goldens | A site can switch the demo content to a templ theme and get the same HTML | 12 |
| 14 | Demo theme in templ (hero included) and the cross-rendering gate on theme blocks | The demo theme renders without Node, identical to React | 13 |

Each milestone ships with its tests and cites ADR 0007 and the ADR it implements.

**Theme stylesheets and fonts (ADR 0047).** Done: `theme.json` declares them, Go serves them under a content-hashed prefix and links them in every page's head after the generated stylesheet, and the editor styles its canvas from the same files.

**Device preview (milestone 11).** Done: the server side (`core/preview`, `render.PreviewHandler`) and the editor's Device preview panel. The entry screen gives the panel its link: it saves the draft, then asks the API for a preview token (`admin/src/admin/EntryEditor.tsx`, `admin/e2e/admin.spec.ts`, `device-preview.spec.ts`).

**Block styles (ADR 0042, `Block-styles.md` milestone 11).** Done once the two stacks are joined: the view builder annotates every block node with `classes` and `id` (`core/render/styles.go`, resolver in `core/styles/resolve.go`), both engines only print them, the page head links the content-hashed stylesheet and carries one `<style nonce>` of custom rules, and the cache key includes the style configuration version. The server loads `theme.json` and `styles.json` at startup and refuses an invalid theme before it listens. The goldens include styled blocks.

## 9. Decisions and open questions

### Decided on 2026-12-11

- **Hosting Node** (was question 2): deferred, out of scope for now. The plan keeps the supervised child process (ADR 0039). Nothing in the `Engine` interface or the protocol prevents running the renderer as a separate service later.
- **Footprint** (was question 3): the "idle memory < 150 MB" target stays, unchanged, for the Go binary alone. The Node renderer has its own budget: idle ≤ 64 MB per process, so ≤ 128 MB for the default pool of two. The render benchmark gate (milestone 10) measures it. The server-only bundle makes it reachable: about 39 MB with React alone in the spike.
- **Rich text in theme blocks** (was question 4): wanted from the start. `x-rubrel-inline` takes `"text"` or `"rich"`, and rich values are stored as ProseMirror inline JSON (ADR 0040), so no migration is needed later.
- **Untrusted themes** (was question 6): ruled out for v1. Themes are trusted code, installed by the site operator (ADR 0041).
- **Node or Deno** (was question 7): Node. Deno stays among the rejected alternatives of ADR 0039.

### Still open

1. **Blocks in templ themes.** Do their blocks also need a React component for the editor? The plan says yes: the React component is the editing component of every theme, kept equal to templ by the tests. The alternative is to preview templ blocks as server-rendered HTML in the canvas, which gives no in-place editing.
2. **Theme packaging.** The plan builds theme JavaScript with the project (compile-time, consistent with immutable production). Is runtime loading of theme bundles ever wanted?
3. **Inertia.** `Technical.md` labels the engine "React SSR (Inertia)". ADR 0039 does not use Inertia's SSR server (see its alternatives). If 0039 is accepted, that label changes to "React SSR".
4. **Keyword name.** The parity review sketched `x-rubrel.inline`. The plan proposes `x-rubrel-inline`, to follow the per-prop convention of `x-rubrel-widget` and `x-rubrel-markdown`.
5. **Harness changes.** Node in the `generated` job, the render benchmark and the budgets above all touch the harness (protected zone) and need explicit approval.

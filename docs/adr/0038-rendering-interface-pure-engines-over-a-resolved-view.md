# 0038. Rendering interface: pure engines over a resolved view

- Status: Proposed
- Date: 2026-12-11
- Target version: MVP
- Source: `docs/specs/Rendering.md`; implements ADR 0007 ("the core exposes a rendering interface")

## Context

ADR 0007 gives a site two engines, React SSR and templ, plus a headless mode, and says the core exposes a rendering interface. It does not say what crosses that interface. Three other decisions constrain the answer:

- ADR 0012 records a cache tag for every object a page reads, through the service layer, so that a block cannot forget one.
- ADR 0007 requires every block to render identically in both engines, which needs the same input on both sides.
- The React engine runs in a Node process (ADR 0039). If theme code in that process could query the database or the network, it would need credentials, and the tags would be recorded outside Go.

## Decision

**Engines are pure functions of a resolved view.** Go loads everything a page shows, records the tags, then hands one JSON-serializable value to the engine. The engine returns HTML and never reads the database, the network or the clock.

```go
// Package render: the interface every engine implements. Themes choose the engine; the core calls it.
type Engine interface {
	Render(ctx context.Context, v View) (Page, error)
}

type View struct {
	Theme    ThemeRef // name and version, also part of the cache key (ADR 0012)
	Template string   // "entry/articles", "home", "404"…
	Locale   string
	Mode     Mode     // Public or Preview
	Nonce    string   // CSP nonce for the page (Technical.md, security)
	Site     SiteView
	Entry    *EntryView        // fields, block tree and resolved references
	Menus    map[string]MenuView
	Globals  map[string]json.RawMessage
}

type Page struct {
	Status int
	Head   Head   // title, meta, links, structured data
	Body   []byte // HTML
}
```

- **Data needs are declared, not fetched.** A theme template states what it needs in the theme manifest (references to include, menus, globals). The view builder loads them through the service layer, with the visitor's permissions, and records the tags as it goes.
- **Theme manifest.** A theme declares its engine once, in `theme.json`: `"engine": "react" | "templ" | "headless"`. A headless theme renders nothing; it still contributes block schemas and editing components to the editor, and a preview URL template for the external front end.
- **Errors.** Every engine returns the same errors: `ErrNoTemplate` (theme bug, a 500 in public mode), `ErrUnavailable` (the engine cannot run: Node down, pool full), `ErrTimeout`, and `*BlockError` (block id, block type, cause) when a component throws. The caller, never the engine, decides what the visitor sees.
- **Failure.** On `ErrUnavailable` or `ErrTimeout`, the page cache serves its stale copy if one exists (soft TTL, ADR 0012); otherwise the visitor gets a 503 page rendered by Go, with `Retry-After`. The core never falls back silently to the other engine: two engines may differ, and a silent switch would hide the outage.
- **Caching.** The full-page cache sits above `Engine`. Engines do not cache, and nothing in `View` is personal in public mode, so equal views give equal pages.
- **Markdown** (ADR 0022) is rendered by Go from the same view, whatever the engine. A templ or headless site must not need Node to answer `Accept: text/markdown`.

## Consequences

- One payload is the engine input, the cross-rendering test input (ADR 0007) and the contract a headless front end can mirror.
- Theme components cannot run queries. A block that needs other entries (a list of recent articles) declares the query in its schema or template, and the view builder runs it. Query blocks get their own ADR when they come.
- `View` and its parts are part of the public theme API and follow the versioning rules. Each part has a JSON Schema, generated from the Go types, that themes can type-check against.
- The Markdown export moves from TypeScript (`admin/src/editor/server.tsx`) to a Go walker, cross-tested against the TypeScript version on the same corpus.
- The `View` of a large page can reach a few hundred kilobytes. Its size is measured in the render benchmark.

## Alternatives considered

| Option | Why not |
| --- | --- |
| Engines fetch their own data (React Server Components style, or templ components calling services) | The Node process would need database credentials or an API token; tags would be recorded in two languages; the two engines would no longer share an input to compare |
| Engines call the public REST API for data | Same as above, plus a network hop per page, and the Node process would need the network (ADR 0039 denies it) |
| Interface returns a stream instead of a buffer | The full-page cache stores whole pages; streaming only helps uncached pages, and React SSR can stream later behind the same interface |
| One engine per block type (mix React and templ on one page) | Doubles the work in both runtimes for every page; ADR 0007 chooses the engine per theme |

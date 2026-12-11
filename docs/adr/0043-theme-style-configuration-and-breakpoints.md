# 0043. Theme style configuration file and breakpoints

- Status: Proposed
- Date: 2026-12-11
- Target version: MVP
- Source: owner request of 2026-12-11 ("a configuration file will set the breakpoints and the other style points"); `docs/specs/Block-styles.md`; theme manifest of proposed ADR 0038

## Context

Block styles (ADR 0042) need one source for these settings:

- breakpoints;
- spacing, font sizes, line heights, palette, radii, borders, shadows;
- layout widths;
- which features each block takes, whether custom values are allowed, and default values per block;
- the block styles (variants) a theme offers.

Six readers use it: the editor, Go validation, CSS generation, the view builder, the headless API and the MCP tool schemas. Proposed ADR 0038 introduces a theme manifest, `theme.json`, for the engine and the data each template needs. It is read by Go only. Gutenberg keeps all of this in one `theme.json`.

## Decision

- **A separate file, `styles.json`, in the theme folder, referenced from the manifest** (`"styles": "styles.json"`). It has its own JSON Schema (`urn:rubrel:schema:theme-styles`) and its own format version (`"version": 1`).
- **Breakpoints** are named, mobile first, and given as a list of minimum widths: `[{"name": "md", "minWidth": "48rem"}, …]`.
  - `base` is implicit: it has no minimum width.
  - Names are lowercase slugs. `base` and the segments of generated class names (`c`, `style`, `align` and the feature names) are reserved. Widths are `px`, `rem` or `em`, strictly increasing.
  - At most four breakpoints besides `base`, to keep the inspector usable.
  - Default when a theme declares none: `md` 48rem and `lg` 64rem.
- **Renames are declared**, never guessed. `"renamed": {"breakpoints": {"desktop": "lg"}, "tokens": {"space-10": "space-9"}}` maps old names to new ones. Go applies it when it reads content and when it saves content again.
  - An unknown name is kept in storage, ignored when rendering and reported in the editor and on the site health page.
- **Read once, by Go, at theme registration.** An invalid file stops startup, as a duplicate extension point does (ADR 0017). Go then:
  - generates the theme's style CSS: token custom properties, preset classes per breakpoint, block style rules;
  - serves the resolved configuration to the API;
  - offers the token names as enums to the inspector, the OpenAPI documentation and the MCP tool descriptions. Request validation does not use these enums: it uses the theme-independent shape schema and the membership check on changed values (ADR 0042), so content saved under an earlier theme still saves.
- **The editor imports the same file at build time**, as it imports block schemas. Its scoped canvas CSS comes from the same generated stylesheet without the breakpoint media blocks, since the canvas resolves breakpoints itself (ADR 0041).
- **No admin editing in v1.** Production is immutable (Technical.md). Breakpoints and scales change with the theme's code, in a deploy. Changing them changes the theme version, which is part of the page cache key (ADR 0012, ADR 0038).
- **Child themes** merge their parent's `styles.json` key by key. Lists (breakpoints, palette entries, block styles) are replaced whole, never merged item by item.

## Decided on 2026-12-11

The owner approved the plan's recommendations; the status stays Proposed until this ADR is merged.

- `styles.json` is a separate file, referenced from `theme.json`.
- Default breakpoints: `md` 48rem and `lg` 64rem, at most four besides `base`.
- No admin overrides of breakpoints or tokens in v1.
- Our own token format; a DTCG importer may come later.

## Consequences

- `theme.json` stays a small manifest that only Go reads. `styles.json` is the theme author's design file, sent to the browser and the API as it is.
- Theme authors write breakpoints once. Preset classes, the canvas, the inspector switcher and the API all follow them.
- The device preview widths of proposed ADR 0041 (390, 820 and 1280 px) become one width per breakpoint. Interaction with PR #33, to settle when both merge.
- A theme may tune scales freely. A removed token degrades visibly, never silently, and the rename map covers planned changes.

## Alternatives considered

| Option | Why not |
| --- | --- |
| A `styles` key inside `theme.json` (Gutenberg's layout) | One file for two audiences: the manifest (engine, template data needs) is Go-only and small; the style file is large, sent to the browser, and versioned at another pace. Referencing it from the manifest keeps one entry point without mixing them |
| W3C Design Tokens format (DTCG) as the file format | Good for tool interoperability, but it has no notion of block supports, breakpoints or block styles; we would wrap it anyway. Import from DTCG can come later |
| Breakpoints set in the admin | Conflicts with immutable production; a site-level override can come later as a setting merged over the file |
| Container queries per block instead of global breakpoints | Every styled block would need a sized container ancestor (`container-type`), which changes layout. The theme's own CSS (Tailwind `md:`) uses viewport media queries, so the two would disagree on one page. Themes can still use container queries in their own CSS |
| Breakpoints from Tailwind's configuration | Ties the core to one CSS tool. The theme kit can generate Tailwind's breakpoints from `styles.json` instead |

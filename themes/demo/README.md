# Demo theme

A minimal theme used by the block editor spike (ADR 0037) to prove that a theme can contribute
blocks to the editor without touching the editor package. Each block is one JSON Schema file in
`blocks/`: its props, its inspector form, its validation and its help all derive from that file.

Each file in `patterns/` is a pattern: a ready-made composition of blocks offered in the inserter's
Patterns tab. A pattern has a `name` (`namespace/slug`), a `title`, a `category` (the group it is
shown in), an optional `description` and its `content`, an array of blocks in the editor's document
format. Leave out block ids: inserting a pattern gives its blocks new ones. Patterns are checked when
they are registered, after the theme's blocks: an unknown block type, a block outside its parent, or
props and children the block's schema rejects stop the registration with the reason.

`styles.json` is the theme's style file (ADR 0043): breakpoints, token scales, palette, layout
widths, block style defaults and block styles. `go generate ./tools/stylesgen` checks it against the
registered blocks and writes `generated/styles.css`, the preset stylesheet served under a
content-hashed name. Never edit the generated file by hand.

`theme.json` also declares the files of every page (ADR 0047): `stylesheets`, linked in that order,
and `fonts`. `fonts.css` names the fonts (SIL Open Font License, texts in `fonts/`), `content.css` is
how pages and core blocks look (under `.rubrel-content`, which the entry template and the editor's page
both carry) and `theme.css` styles the theme's own blocks. The editor imports the same files
(`admin/src/demo-theme/stylesheet.ts` and `content-stylesheet.ts`): add a stylesheet in both places, a
test checks they match. Write them without `@import`, which the server refuses.

## Block components

A theme block is rendered by a React component (`admin/src/demo-theme/Hero.tsx`), written once and
used by the server renderer, the public site and the editor canvas (docs/specs/Rendering.md). It
imports from the theme kit (`admin/src/theme`), never from the editor package:

- `BlockProps`: the block's `attrs` (defaults filled in), its `children`, and the `className` and `id` Go
  resolved for it (ADR 0042). Page templates and the server entry import from `theme/server`.
- `<EditableText prop="headline" as="h2" />`: where a text prop appears. Everywhere but the editor it
  renders the prop as escaped text in the chosen element (nothing when an optional prop is empty;
  without `as`, the bare text). The editor swaps in an editable region for the props marked
  `x-rubrel-inline` (ADR 0040).
- `useEditing()`: true in the editor, for what only an editor needs to see (an empty button).
- `BlockScope`: what renderers wrap around a component to give it its block; themes never use it.

The kit's public part stays under 1 kB brotli and holds no editor code (a lint rule and
`admin/src/theme/budget.test.ts` enforce both).

`theme.json` is the theme's manifest (ADR 0038): its engine, its block folder, its style file
(`styles.json`, ADR 0043) and its templates. `home` renders `/`, and `index` (or `index/<collection>`)
renders the list of a collection at its URL pattern without `{slug}`; both receive the page's `list`
(ADR 0051), and so does `term` (or `term/<collection>`), the page of a term. To see what a template receives before the React engine
exists, serve in local development with `RUBREL_THEME_DIR=themes/demo RUBREL_RENDER_ENGINE=debug
RUBREL_API_UNAUTHENTICATED=allow`: every page then shows its resolved view, drafts included.

## Server bundle (React engine)

`npm run build:server` (in `admin/`) builds `server/renderer.cjs`: Rubrel's renderer and this theme's
components and templates in one self-contained file, without editor code. Rubrel copies it into a
private folder and runs it under `node --permission` (ADR 0039). It is a build output, not committed
(`themes/*/server/` is ignored); `make theme-server` builds it, and the Go tests need it.
Run the demo site with `RUBREL_THEME_DIR=themes/demo`. `RUBREL_NODE`, `RUBREL_RENDER_PROCESSES` and
`RUBREL_RENDER_QUEUE` tune the Node pool.

## templ version

`themes/demo/templ` is the same theme in templ (ADR 0007): the page templates in `templates.templ`, the hero in `hero.templ` (its props are generated from `blocks/hero.schema.json` into `props_gen.go`), compiled with the binary and rendered without Node. `RUBREL_RENDER_ENGINE=templ` renders the theme with it, whatever its manifest says, and a manifest with `"engine": "templ"` does so too. The React goldens in `testdata/render/golden` are the reference: `go test ./themes/demo/templ` renders the whole corpus and compares. After editing a `.templ` file, run `make generate`.

## Menus and global content

`theme.json` names, per template, the menus and global content to load (`menus`, `globals`: collection
handles, F-CONT-07). The demo templates print the `header` menu above the page, and the `text` field of
the `site` global with the `footer` menu below it. Whatever does not exist, or is not published, is left
out.

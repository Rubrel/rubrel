# Core block schemas

The layout and content blocks every Rubrel site has (ADR 0037). One JSON Schema per block: the editor node,
the inspector form, API validation, Markdown rules and help all derive from these files. The Go
side embeds them from here; the admin imports them at build time.

A container may list ready-made arrangements of its children in `x-rubrel.layouts`: each layout
gives the props of every child (`columns` offers 50 / 50, 33 / 67, 25 / 50 / 25…). The editor shows
them in the inspector next to a control for the number of children, bounded by
`x-rubrel.content.min` and `max`. Removing children never drops their content: it moves into the
last remaining child.

## Schema vocabulary

Every keyword below is checked when a block registers (`admin/src/editor/schema.ts`): an unknown one
is an error, never silently ignored.

`x-rubrel.icon` is the block's icon in the inserter, the `/` menu, the toolbar, the list view and
the inspector (ADR 0048): a Lucide icon name among those of `admin/src/editor/icon-set.ts`. A block
without one, or with a name outside the set, shows a box.

`x-rubrel.content` says what a block holds:

- `"none"` (default): a leaf, edited only through the inspector (spacer, theme hero).
- `"blocks"`: any blocks (group, section, column, details).
- `{ "only": [...], "min", "max" }`: only the listed block types, within bounds (columns, buttons).
- `"text"`: one line of plain text typed in the block itself, without formatting (a button label).
  Enter starts a new block of the same type after it; Backspace in an empty one removes it.
- `"table"`: rows of cells holding formatted text (table). Rows and cells are parts of the table,
  not blocks: no id, no inspector, no rail. A table block may declare a boolean `headerRow` prop:
  the first row then renders as `<thead>` with `<th scope="col">`.

`x-rubrel.supports` lists the style features a block takes (ADR 0042): `spacing`, `dimensions`,
`typography`, `textAlign`, `color`, `border`, `shadow`, `align`, `anchor` and `className`. A key is
`true`, `false`, a list of its sub-keys (`"margin": ["top", "bottom"]`) or an object of them. Every
block takes additional CSS classes unless it says `"className": false`; every other feature is off
unless declared. Go reads it in `core/styles` (an unknown feature is an error) and a theme's
`styles.json` may only narrow it. The editor reads it from milestone 3 of `docs/specs/Block-styles.md`.

`x-rubrel-token` on a string prop takes its choices from a scale of the theme's `styles.json` (`spacing`,
`color`, `fontSize`…) instead of an `enum`: the inspector lists the scale's tokens, so the scale has one
source (the spacer's `height` is a step of the spacing scale). A `default` must be a token of the scale.
The ad hoc style props of the first layout blocks moved to supports (`group.padding` and
`columns.gap` to `spacing`, `section.background` to `color`, `section.width` to `align`,
`section.anchor` to `anchor`): they are not in production, so no data migration was needed.

`x-rubrel-widget` changes the control of a string prop: `"textarea"`, or `"asset"` for the ID of a
file of the media library, chosen with the host's picker and never typed (ADR 0049). Any other value
is an error. The `image`, `file`, `video` and `audio` blocks hold such a prop; the server resolves it when it
renders a page. `x-rubrel-accept` says what kind of file the prop takes: `"image"`, `"video"`, `"audio"`,
`"captions"` (WebVTT), or, without it, any file but an image. The picker and the upload follow it, and Go shows
nothing for a file of another kind. `"embed"` is the address of a video of another site: the server says what
visitors will get of it, under the field.

`x-rubrel-markdown` gives a prop a role in the block's Markdown export; unmarked props are not
exported, and a leaf block with no marked prop is left out of the Markdown entirely (spacer):

- `heading`: a `##` heading; `paragraph`: a paragraph; `strong`: a bold line (details summary).
- `linkLabel` and `linkUrl`: a link, its URL filtered by `safeUrl`. A `"text"` block's own text is
  the link label (button); without a safe URL, the label is exported alone.

`x-rubrel-inline` on a prop (ADR 0040) says editors type it in the canvas, inside the block's rendering,
and not in the inspector. The value `"text"` is plain text on one line: the prop is a `string` with no
`enum`, `format`, `x-rubrel-token` or `x-rubrel-widget`, and holds no line break (`maxLength`, `minLength` and
`required` apply as editors type, and in Go). The block's React component marks where the prop appears with
`<EditableText prop="headline" as="h2" />`; a block with inline props needs a component. Where the
theme cannot render the block (no component, or it failed), the prop is typed in the inspector. The TypeScript
reader (`schema.ts`) rejects any other value, and `core/validation` checks the keyword with the schema.

`"rich"` is text with bold, italic, code and links on one line. The prop has no `type`: it is a
`"$ref": "urn:rubrel:schema:inline-rich"`, and holds an array of ProseMirror text nodes, never HTML. Links
store `href` only, held to the `safeUrl` rules; code takes no other mark. `maxLength`, `minLength` and
`required` count the plain text. The canvas edits it in a small nested view (Mod-b, Mod-i, Mod-e, Mod-k,
Alt+F10 for its toolbar); a block that is not rendered gets the same field in the inspector. Markdown
export writes inline Markdown; plain text drops the marks. `core/richtext` (Go) and
`admin/src/theme/rich.ts` are tested on the same corpus, `core/richtext/testdata/corpus.json`.
Keys in the canvas region: Enter moves to the next inline prop of the block, then out of the block, to
what follows it; Escape selects the block; undo and redo are the editor's. No formatting, no line breaks.

Props with `"format": "uri"` are filtered by `safeUrl` everywhere: when pasted HTML is parsed, in the
editor's DOM, in server rendering and in Markdown. The inspector warns when a typed link would be left out.

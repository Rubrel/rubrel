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

## Block components

A theme block is rendered by a React component (`admin/src/demo-theme/Hero.tsx`), written once and
used by the server renderer, the public site and the editor canvas (docs/specs/Rendering.md). It
imports from the theme kit (`admin/src/theme`), never from the editor package:

- `BlockProps`: the block's `attrs` (defaults filled in) and its `children`.
- `<EditableText prop="headline" as="h2" />`: where a text prop appears. Everywhere but the editor it
  renders the prop as escaped text in the chosen element (nothing when an optional prop is empty;
  without `as`, the bare text). The editor swaps in an editable region for the props marked
  `x-rubrel-inline` (ADR 0040).
- `useEditing()`: true in the editor, for what only an editor needs to see (an empty button).
- `BlockScope`: what renderers wrap around a component to give it its block; themes never use it.

The kit's public part stays under 1 kB brotli and holds no editor code (a lint rule and
`admin/src/theme/budget.test.ts` enforce both).

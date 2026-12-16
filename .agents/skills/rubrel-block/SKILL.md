---
name: rubrel-block
description: Add a theme block to Rubrel, one JSON Schema file plus one React component, so that it appears in the editor, the canvas and the public site. Use when a task adds a block, a block field, a pattern or a block style to a theme.
---

# Add a theme block

A block is one JSON Schema file. Its props, its inspector form, its validation and its help all derive from
that file (`themes/demo/README.md`, ADR 0037, ADR 0040). The same React component renders it on the server, on
the public site and on the editor canvas.

The demo theme is the worked example: `themes/demo/blocks/hero.schema.json` and `admin/src/demo-theme/Hero.tsx`.
For another theme, use its own folders (see `rubrel-theme`).

## Steps

1. **Schema** in `themes/<theme>/blocks/<name>.schema.json`: copy `hero.schema.json`. Keep
   `additionalProperties: false`, a `title` and `default` per prop, and the `x-rubrel` object (`name`, `icon`,
   `category: "theme"`, `supports`). Mark a prop `x-rubrel-inline` (`text` or `rich`) to edit it on the canvas, and
   `x-rubrel-markdown` to say how the block becomes Markdown for agents.
2. **Component** in `admin/src/<theme>-theme/<Name>.tsx`. Import only from the theme kit (`../theme`):
   `BlockProps`, `EditableText`, `useEditing`, `safeUrl`. Never import from the editor package. Write the text of
   inline props with `<EditableText prop="..." />`. Take `className` and `id` from the props: Go resolved them
   from the block's styles (ADR 0042).
3. **Register** the block in three places of the theme: `index.ts` (`registry.register(schema)`, for the editor),
   `components.ts` (name to component) and `server.ts` (`blocks` and `components`, for the server bundle).
4. **Styles**: add the block's rules to the theme's `theme.css`, and its style defaults to `styles.json` if it uses
   presets. Then `go run ./tools/stylesgen -theme themes/<theme>` checks `styles.json` against the registered blocks and
   rewrites `generated/styles.css`. Never edit the generated file.
5. **templ** (only if the theme also ships `themes/<theme>/templ`): add the `.templ` component and run
   `make generate`, which also regenerates the props from the schema.
6. **Patterns** are ready-made compositions: one JSON file per pattern in `themes/<theme>/patterns/`, checked when
   registered.

## Check

- `make theme-server` builds the server bundle (`themes/<theme>/server/renderer.cjs`, not committed). Serve with
  `RUBREL_THEME_DIR=themes/<theme>` and open the editor: the block is in the inserter.
- Tests: a Vitest test for the component (`admin/src/theme/blocks.test.tsx` shows how), and the render goldens
  (`testdata/render`) if the block is in the corpus: `make generate` rewrites them, review the diff.
- Accessibility: the block's markup must pass axe (`admin/e2e/theme-blocks.spec.ts`, `make front-a11y`). Real
  elements (`button`, `a`, headings), contrast of at least 4.5:1, no color alone to carry meaning.
- Size budgets: `admin/.size-limit.json` is a gate. If a budget is exceeded, make the code smaller or load it
  lazily; do not raise a budget without the owner's approval.

## Do not

- Do not copy Gutenberg code, CSS, icons or text (GPL, ADR 0010). The editor is Tiptap; the format is ours.
- Do not render raw HTML from a prop. Links go through `safeUrl`.

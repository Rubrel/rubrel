# 0048. Editor panels: block icons from the schema, shared list, controls of the inspector

- Status: Proposed
- Date: 2026-12-14
- Target version: MVP
- Source: owner feedback on the editor's panels; `docs/specs/Editor-Gutenberg-parity.md` (C10 to C12, C16, C17, E14, G30, G41, G51)

## Context

The block inserter, the `/` menu and the inspector worked but looked unfinished: blocks were lines of
text, patterns small, settings showed raw token names and browser range inputs. Blocks come from JSON
Schemas, theme blocks included, so a block's presentation has to come from its schema too. The editor's
chunks are close to their size budgets.

## Decision

1. **A block declares its icon** in `x-rubrel.icon`, a Lucide name (ADR 0028). The registry rejects a
   value that is not shaped like one. The editor ships a curated set (`admin/src/editor/icon-set.ts`),
   in a lazy chunk; a name outside the set, or no name, shows a box. Core text blocks, which have no
   schema, get their icon from the editor. Go ignores the key.
2. **One list** (`SearchList`) serves the inserter's blocks and patterns and the quick inserter: a
   search box, a grouped listbox, an empty state. Blocks are tiles, patterns are preview cards. The
   `/` menu shares its option component.
3. **A theme scale is a row of buttons** (a radio group) up to seven steps, a slider beyond. Steps are
   named (token title, or S, M, L...), and the CSS value is read beside the label. Short enums of a
   block's form are radio groups too.
4. **The inspector** opens with a card naming the block (icon, name, description), then collapsible
   sections. Settings and Styles tabs appear only for a block that has both settings of its own and
   styles; otherwise its sections show at once. Advanced is always last, closed at first. Per-side
   spacing is a box of four lists.
5. **A pattern preview** is the pattern laid out 30rem wide and scaled to its card, as tall as its
   content within bounds, with the blocks' style classes and the theme's paper and ink colours. The
   inserter is wider on the Patterns tab, over the canvas's edge.

The design was compared with Gutenberg's for ergonomics only: no code, style, icon or wording of it
is used (ADR 0010).

## Consequences

- A theme author picks an icon among the set; adding one is a change to the editor. The whole Lucide
  library would cost far more than the few kilobytes of the set.
- New lazy chunks have their own size budget.
- Controls changed role (slider to radio group, per-side sliders to lists, spacer height and column
  width to radio groups): tests and assistive technology see the new roles.

## Alternatives considered

- **The schema carries an SVG.** Any icon at all, but markup from a theme injected in the admin, and no
  consistent style.
- **Every Lucide icon, loaded by name.** More than a thousand chunks or one very large one.
- **Sliders everywhere.** Compact, but the steps have no names until chosen.

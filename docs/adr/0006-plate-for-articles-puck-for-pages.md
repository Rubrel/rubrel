# 0006. Plate for articles, Puck for pages

- Status: Superseded by [0037](0037-one-block-editor-for-all-content.md)
- Date: 2026-12-10
- Target version: MVP
- Source: `docs/DECISIONS.md`, `Editing and rendering › Articles`; `Editing and rendering › Pages`

## Context

Two distinct editing uses: fluid writing of articles and visual composition of pages from the theme's blocks.

## Decision

**Articles**: Plate, with Markdown shortcuts while typing, pasted Markdown converted to blocks and a `/` menu for special blocks.

**Pages**: Puck, with text editing directly in the blocks; the "Rich text" block embeds Plate; the inspector keeps the settings.

## Consequences

- Entries remain typed JSON (Plate tree, Puck tree), never stored HTML.
- Two MIT libraries to isolate behind our components.

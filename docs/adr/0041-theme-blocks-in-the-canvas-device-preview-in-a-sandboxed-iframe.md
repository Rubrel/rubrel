# 0041. Theme blocks in the canvas, device preview in a sandboxed iframe

- Status: Proposed
- Date: 2026-12-11
- Target version: MVP (canvas) / v1.0 (device preview, F-EDIT-06)
- Source: `docs/specs/Rendering.md`; editor parity review (PR #32: entry C3, "Later" rows for pattern previews and device sizes); owner decision of 2026-12-11 (no untrusted themes in v1)

## Context

The parity review leaves two rows waiting on ADR 0007: pattern previews and preview at device sizes. Entry C3 adds a visual preview of theme blocks in the canvas. They do not all need server rendering:

- **In the canvas and the inserter**, the admin already runs React. It can render the theme's block components in the browser, with the same components the server uses. Two problems remain: theme CSS can leak into the admin, and admin CSS into the blocks.
- **At device sizes**, media queries respond to the viewport, not to the width of a box. Narrowing the canvas does not reproduce a phone. A faithful preview (F-EDIT-06) needs a real viewport, so an iframe, and the full page around the content: header, menus, template.
- Theme JavaScript running in the admin page runs with the editor's session. Themes are trusted code, installed by the site operator, as Go modules are (ADR 0009). Untrusted or marketplace themes are ruled out for v1 (owner decision, 2026-12-11). Even so, the less theme code runs in the admin origin, the better.

The editor canvas (Tiptap, toolbars and popovers positioned against the page, drag and drop, the latency gate) was built in the admin document.

## Decision

- **Canvas: same document, scoped theme styles.** Block node views render the theme's React component in the admin document.
  - The theme stylesheet is built a second time for the editor, with every rule scoped under the canvas root (`.rubrel-canvas`) and placed in a cascade layer below the admin's.
  - Admin styles do not target elements inside a block's rendering.
  - Block previews in the inserter (patterns) use the same components and styles, scaled down.
- **Device preview: an iframe of the real page.** The preview shows the page rendered by the site's engine (React SSR or templ, ADR 0038) for the current draft, at three widths: phone 390 px, tablet 820 px, desktop 1280 px.
  - The iframe has `sandbox="allow-scripts"` without `allow-same-origin`, so the page cannot read the admin's cookies or DOM.
  - The draft is reached with a signed, short-lived preview token scoped to one entry revision, never with the session.
  - For a headless theme, the same iframe opens the theme's preview URL template with that token.
- The canvas stays the editing surface. The device preview is read-only and refreshes after edits (debounced), not on every keystroke.

## Consequences

- C3 and pattern previews do not wait for the Node renderer. They ship as soon as the theme's components load in the admin.
- The device preview needs a running engine. It comes after the React SSR milestone, and is the only feature in this list that does.
- Themes are built twice for CSS (site and editor). The theme kit provides the build step, so theme authors write their styles once.
- Theme code runs in the admin page through the canvas. This is acceptable because untrusted themes are ruled out for v1: themes are trusted code, installed by the site operator, never from the admin. Opening Rubrel to untrusted themes later would need the canvas itself in a sandboxed frame and a stronger runtime than Node's permission model, under a new decision.

## Alternatives considered

| Option | Why not |
| --- | --- |
| Whole editor canvas in a same-origin iframe | Real viewport and full style isolation, but toolbars, popovers, drag and drop, focus and the list view would all cross a frame boundary. The canvas work of ADR 0037 would be redone, with no security gain (same origin) |
| Shadow DOM around each block | Style isolation without a frame, but ProseMirror selection and focus across shadow roots are fragile, Tailwind's global preflight does not apply inside, and media queries still see the whole window |
| Canvas narrowed to a device width | Cheap, but media queries do not respond; it would not meet F-EDIT-06 |
| Device preview rendered client-side inside the iframe | Avoids a server round trip, but shows only the content, not the template, menus and globals, and would not work for templ themes |
| Same-origin preview iframe with the session cookie | Simpler, but theme scripts in the preview could act as the editor |

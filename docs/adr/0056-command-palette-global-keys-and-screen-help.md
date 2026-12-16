# 0056. Command palette, global keys and screen help

- Status: Proposed
- Date: 2026-12-14
- Deciders: Olivier
- Target version: MVP
- Refines: [0014](0014-single-capability-registry.md), [0046](0046-admin-sessions-and-admin-app.md), [0048](0048-editor-panels-icons-and-controls.md)

## Context

F-RECH-01 asks for a ⌘K palette with search and actions across the admin, according to permissions.
F-AIDE-01 asks for help on every screen. The editor already uses `Mod-k` to add a link, and has its own
keyboard shortcuts sheet. ADR 0014 says that the palette reads the capability registry, but no route
gives the admin that registry, and nothing is exposed to it yet except the publication capabilities.

## Decision

- **The chord.** `Mod-k` opens the palette wherever nothing else used the key: in the editor's text it
  still adds a link, as in Gutenberg. The admin listens on the window and ignores an event already
  handled, so no editor shortcut changes. The editor's top bar has a button for the palette.
- **What the palette holds.** Screens (the sections of the navigation and each collection), the forms
  that act (new entry, new collection, fields, upload), sign out, help, and content: entry titles, one
  query per collection with the `contains` filter of ADR 0011, and media files. Everything shown is
  derived from the session's permissions and the server's answers; the server checks each request.
- **No write from the palette.** It only opens screens. An action that changes content must come from
  the capability registry (ADR 0014); exposing it needs a route that lists and runs the capabilities of
  the `palette` surface. That route touches permissions and is left to its own change.
- **Help.** Each screen has a short text under the key `help.<screen>`, shown with the keyboard
  shortcuts (`Mod-/` or `Shift-Alt-h`), the keys named for the platform. In the editor's text the same
  chords open the editor's own sheet.
- **No cmdk, for now.** ADR 0028 and the design system name shadcn `Command` (cmdk). cmdk depends on
  Radix Dialog, which brings `tslib`, under 0BSD: not on the licence allowlist, a protected file. The
  palette is a small WAI-ARIA combobox in a native dialog instead. Adding 0BSD to the allowlist (it is
  as permissive as ISC) would let cmdk replace it.

## Consequences

- Content search costs one request per collection, and finds text in titles only. A global search route
  (and the hybrid search of F-RECH-02) replaces it when it exists.
- The palette matches labels by the words typed, without the fuzzy ranking cmdk would give.
- On screens under 24rem the editor's top bar has no palette button; the way back leads to a screen
  that has one.
- The help texts are in the admin. F-AIDE-02 (modules and site overrides) will serve them from the
  server under the same keys.

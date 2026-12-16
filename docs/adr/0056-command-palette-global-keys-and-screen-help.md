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
- **No write from the palette, except through the registry.** The palette's own commands only open screens.
  An action that changes content comes from the capability registry (ADR 0014), as described in "Running
  capabilities" below.
- **Help.** Each screen has a short text under the key `help.<screen>`, shown with the keyboard
  shortcuts (`Mod-/` or `Shift-Alt-h`), the keys named for the platform. In the editor's text the same
  chords open the editor's own sheet.
- **No cmdk, for now.** ADR 0028 and the design system name shadcn `Command` (cmdk). cmdk depends on
  Radix Dialog, which brings `tslib`, under 0BSD: not on the licence allowlist, a protected file. The
  palette is a small WAI-ARIA combobox in a native dialog instead. Adding 0BSD to the allowlist (it is
  as permissive as ISC) would let cmdk replace it.

## Running capabilities (amendment, F-RECH-01, F-IA-06)

Two routes serve the `palette` surface of the registry. They are for people: a site agent is refused.

- `GET /api/v1/palette/capabilities[?collection=handle]` lists the capabilities the caller may run: those of
  the registry exposed to the palette for which `Authorizer` grants one of the capability's permissions. Each
  carries its title and description keys, the collection, the input properties it requires, `read_only` and
  `destructive`. A capability the caller may not use is not listed, as a refused read answers 404 (ADR 0011).
- `POST /api/v1/palette/run` with `{capability, input, confirm}` runs one. It is the registry's `Invoke` with
  the same `Authorizer` as every route of the API, into the same `content.Service` methods, so own scope, field
  rules, the publication workflow (the approved `revision`), the block-styles guard and the audit log apply
  unchanged: the palette can never do what the caller could not do through the API. The permission is checked
  before anything else, so that a refusal does not depend on what was sent with it; a refused attempt to
  publish is written to the audit log, as through the API. A capability declared `Destructive()` (unpublish,
  archive, restore a revision, move to the trash) answers 422 without `confirm: true`: the server enforces the
  confirmation, the palette only asks for it.
- The registry gained two capabilities for the API and the palette, never for MCP or agents: `duplicate`
  (create a draft copy; it needs `create`, reads the entry as the caller may, and passes the styles guard as a
  new write) and `trash` (`delete`, with its scope; an entry others point to is still a 409, to be confirmed on
  the entry's screen).
- In the admin, on the screen of an entry, the palette adds the capabilities that need no more than the entry
  (`id`, `revision`) and fit its status. A command that acts shows its result, or the server's refusal, in a
  live region (`role="status"`); a destructive one first asks "are you sure?" with the safe button focused. What
  is typed in the editor is saved before the revision is read, and the screen is read again when the palette is
  closed.
- Re-authentication (ADR 0052) is not asked: nothing the registry exposes to the palette is sensitive in that
  sense, and the API does not ask it for these actions either. A capability that should ask for it needs a
  declaration for it in the registry first.

## Consequences

- Content search costs one request per collection, and finds text in titles only. A global search route
  (and the hybrid search of F-RECH-02) replaces it when it exists.
- The palette matches labels by the words typed, without the fuzzy ranking cmdk would give.
- On screens under 24rem the editor's top bar has no palette button; the way back leads to a screen
  that has one.
- The help texts are in the admin. F-AIDE-02 (modules and site overrides) will serve them from the
  server under the same keys.

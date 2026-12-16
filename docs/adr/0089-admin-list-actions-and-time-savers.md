# 0089. Time savers of the admin: list actions, views, toasts

- Status: Proposed
- Date: 2026-12-16
- Deciders: Olivier
- Target version: MVP
- Refines: [0086](0086-admin-interface-on-shadcn-ui.md) (its open question about toasts),
  [0056](0056-command-palette-global-keys-and-screen-help.md)

## Context

Every change of state meant opening the entry. Publishing five drafts took some twenty clicks, a list could
only narrow the pages already loaded, and the home screen looked for reviews among the latest entries only.

## Decision

- **No new API.** An action on several entries is one call per entry, made one after the other, on the
  endpoints the entry's own screen uses. Each call passes the same permission and workflow checks and leaves
  the same audit line; a refusal is reported for its entry and the others go on. What the admin offers follows
  `can_publish` and `can_delete`, as hints only. It is not atomic: a bulk action stopped half way (tab closed,
  network lost) has done its first entries.
- **What reaches the public is asked first**: publish, unpublish, archiving something online, trash.
- **Undo only where it is exact**: archiving drafts (undone by unarchive). The API has no way out of the
  trash, so the trash keeps its confirmation; a restore capability would be its own decision, since it can put
  content back online.
- **The server narrows and sorts lists** (ADR 0011): status, title, terms. The last view of a collection is
  kept for the visit; views saved by name are kept in the browser, not on the server, so they are not shared.
- **Toasts** (Base UI, no new library) say what a list action did, with Undo. They replace the list's
  `role="status"` line, so nothing is announced twice. Screens that say their result in place keep doing so.
  A toast waits while hovered or focused; what it undoes can also be undone from the Archived view.
- **No single-key shortcuts** (WCAG 2.1.4): Mod-K, Mod-Enter ("create and add another"), Shift-click and
  Escape, listed in the help.
- The sidebar links the collections; the home starts an entry and lists drafts, reviews and schedules; the
  palette offers the latest entries before anything is typed.

## Consequences

- A row of a list keeps the stretched link of the other tables; its controls sit above it.
- The sidebar asks for the collections at each screen change, and the home four lists per collection (six
  collections at most).
- Several budgets of `admin/.size-limit.json` rise and five are added.

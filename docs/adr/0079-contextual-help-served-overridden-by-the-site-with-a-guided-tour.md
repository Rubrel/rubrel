# 0079. Contextual help served by the server, overridden by the site, with a guided tour

- Status: Proposed
- Date: 2026-12-15
- Deciders: Olivier
- Target version: MVP
- Source: `docs/specs/Vision-and-functional.md` (F-AIDE-01, F-AIDE-02)
- Refines: [0056](0056-command-palette-global-keys-and-screen-help.md), [0013](0013-permission-and-token-model.md)
- Departs from: [0029](0029-guided-tours-driver-js.md) (see "The tour")

## Context

ADR 0056 put one help text per screen in the admin bundle. A site could not change it, a module could not add
its own, and fields, collections and actions had no help at all. F-AIDE-01 asks for four levels (hint,
tooltip, panel, guided tour) for every screen, collection, field and action; F-AIDE-02 asks that modules
declare their help and that the site administrator can override or enrich it.

## Decision

### Keys and levels

- A key is `<kind>.<name>`: `screen.<name>`, `collection.<handle>`, `field.<collection>.<path>` (the path joins
  the keys of the groups with dots), `action.<name>` (a capability identifier for a module's capability) and
  `tour.<name>`. The grammar is checked on every declaration and every write.
- An entry has up to four levels: `hint` (one line under the control), `tooltip` (a sentence on request),
  `panel` (the longer text of the help panel) and, for a tour, `steps` (`target`, `title`, `body`).
- Help is plain text with limits (200, 300 and 4000 characters; at most eight steps). `<` and `>` and control
  characters are refused, and the admin shows the text as text: nobody who writes help can script the admin.

### Where the text comes from, and who wins

For one key and locale: **site override, then module declaration, then the schema.** The core and every
module declare through the same `Declarer` (`core/help.Registry`); the core ships `catalog/<locale>.json`,
embedded in the binary. The schema contributes the hint of a field from its own `description`
(`model.Field.Help`) and is never copied into the catalog (AGENTS.md, rule 1). Levels merge one by one: a site
that writes only a tooltip keeps the shipped hint and panel. Resetting deletes the override.

Locales: a request for `fr-ca` tries `fr-ca`, then `fr`, then `en` for what is shipped; overrides are read for
`fr-ca` and `fr` only, so an override written in English is not shown in French in place of a translation.
Translating is adding `catalog/fr.json`, not changing code.

### Storage and permission (migration 0012)

- `help_entries (key, locale, hint, tooltip, panel, steps, updated_by, updated_at)`: only what a site wrote.
  Upgrading the product improves the shipped text without touching it.
- `help_tours_seen (user_id, tour, seen_at)`: a tour starts by itself once per person; deleting the person
  deletes the row.
- A new permission resource `help`, action `manage` (amending ADR 0013), given by the migration to the site
  administrator; the technical administrator is unrestricted. A token cannot hold it: the routes answer
  sessions only, like webhooks and accounts. Every override and reset writes its audit line in the same
  transaction (`help.override`, `help.reset`: the key, the locale and the levels, never the text); a refusal is
  recorded.

### Routes (admin prefix, signed-in sessions)

`GET /admin/help?locale=` (any signed-in person: the effective help and the tours seen),
`GET /admin/help/entries?locale=` (every key with shipped, site and effective text, and the keys that nothing
declares any more, which can only be reset), `PUT` and `DELETE /admin/help/entries/{key}?locale=` (manage),
`PUT` and `DELETE /admin/help/tours/{tour}` (the caller's own). Collections the caller cannot read, and their
fields, are not in the catalog.

### The admin

- The help panel, the hints and the tooltips read the served catalog, fetched once per sign-in in a shared
  lazy chunk. If it cannot be loaded, every screen works without help and the panel says so.
- A field's hint replaces its schema help in the entry form; a tooltip is a button at the end of the field,
  shown on hover and focus, kept while the pointer is over it, dismissed by Escape (WCAG 1.4.13), inside the
  field's own box so that it never leaves the screen at 390 px.
- A screen "Help texts" (permission `help.manage`) lists the keys with filters and edits the levels, showing
  the shipped text under each one.
- **The tour.** The first tour, `tour.first-article`, starts once per person on the first entry they open. It
  is a hand-written card of about 0.7 kB (brotli) in a lazy chunk, no library: it is non-modal, takes no
  focus, announces each step in a polite live region, ends with Escape, "Skip the tour" or the last step, is
  remembered on the server, and can be started again from the help. A step whose target is not on the screen
  is shown without pointing at anything. This departs from ADR 0029, which chose driver.js: the lane asked
  for no library, and the tour needs none of driver.js's features (overlay, popover placement); ADR 0029
  stays valid should a richer tour be wanted.

## Consequences

- The strings `help.<screen>` left the admin bundle; `commands.test.ts` now checks that each screen has a panel
  in the shipped catalog.
- The help assistant (F-AIDE-03) can answer from the same catalog and cite the key.
- Modules declare help by calling `Declare(module, locale, entries)` before the server starts; lane F's
  registry will call it. A duplicate key across modules is refused.
- A key that the site overrode and that nothing declares any more stays in the table until it is reset.

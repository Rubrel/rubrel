# 0082. Terms, term pages and the ordering screen

- Status: Proposed
- Date: 2026-12-15
- Deciders: Olivier
- Target version: MVP
- Source: F-CONT-01, F-CONT-06
- Refines: [0050](0050-content-model-compiled-into-the-schema.md), [0078](0078-indexed-fields-manual-and-tree-order-include-and-duplicates.md)
- Migration: none (0013 is not used)

## Context

F-CONT-06 asks for hierarchical or flat classifications, attached to collections, each term with its blueprint
and its optional public page. ADR 0050 chose to build them from collections: a classification is a collection
whose entries are the terms, a reference field attaches them, and a `parent` field makes a tree. The model
worked, but nothing presented it as taxonomy: no way to order terms, to tell which collections hold terms, to pick
terms in a tree, to list the entries of a term, or to show a term page that lists them. ADR 0078 added the order
(`sort_position`, `_position`, `_tree`, `<collection>.reorder`) with no screen and no HTTP route.

## Decision

**Terms stay entries; there is no `terms` table.** Nothing in the requirement needs one: a term has a blueprint
(it is an entry), a page (its collection's URL pattern), revisions, publication and permissions. Migration 0013 is
not used. The `entry_relations` table stays a separate question.

**Filtering by term is the existing filter.** `filter={"topic":"<id>"}` for a single reference,
`{"tags":{"contains":"<id>"}}` for a list, `in` for several terms. A field hidden from the caller is an
`unknown_field`, as for any filter. This is covered by a test over HTTP; the grammar did not change.

**The collection says what it is.** `GET /collections` and `GET /collections/{c}` return `classification` and
`can_reorder`. `can_reorder` is true when the sort mode is manual or tree and the caller may update every entry
(not only their own). The admin offers the ordering controls on that alone.

**Ordering over HTTP.** `POST /collections/{collection}/reorder` with `{"ids": [...]}` (1 to 1000) answers 204.
It calls `Service.Reorder`, so the audit entry, the cache invalidation and the refusals of ADR 0078 hold. **An
agent never places entries**, whatever it was granted, on every surface: ADR 0078 kept the capability off MCP and
agents; the new route would otherwise have been open to an agent's token. A date-sorted collection answers 422.

**The ordering screen.** A lazy chunk, opened from an "Order" button on the entries list of a collection the
caller may reorder. Rows come in display order (depth first in a tree); each has real buttons (move up, move
down, move under the one above, move out of its parent), disabled at the ends and where they do not apply, named
with the entry ("Move up: News"). Alt plus an arrow key does the same while a button of the row has the focus.
The focus follows the button used, or moves to the row's next enabled one; each move is announced in a status
region. Nothing needs a pointer. It reads at most 1,000 entries (10 pages of 100) and says so beyond that; a
call places the siblings of one parent, which is how a tree is ordered (ADR 0078).

- **Placing siblings is immediate**: it is the site's order, and goes live at once.
- **Changing the parent is an edit of the entry**: moving a term under another, or out, reads the entry, changes
  `data.parent` and writes it back with its revision (a 409 if someone else saved first), then places the new
  siblings. It changes the working copy: **the new place reaches the site when the entry is published**, and
  the screen says so. Tree order of the public pages follows the published parent.
- The two calls are not atomic. If the second fails, the entry has its new parent and an unplaced position,
  which is consistent (it comes last); the screen reloads from the server and shows the failure.

**The public index follows the order.** The index page of a collection sorted by hand or as a tree lists its
entries in the order its editors gave (`_position`, `_tree`: a tree index is flat, in tree order); a collection
sorted by date keeps the newest change first, and so does the home page. Without this the order would have shown
in the API only. An ID sent to the reorder route that is not an entry of the collection (another
collection's, one in the trash, a missing one, or no ID at all) is a 404 that places nothing.

**The entry list** of a manual or tree collection is listed in its order (no `sort`, so the server's default),
and a date collection is unchanged. When the collection has reference fields that point to a classification, the
list offers one choice per field ("Filter by Topic") that narrows the list on the server.

**The term picker** is the reference field. When it points to a classification, the choices come in the site's
order and a tree is indented (the select prefixes the depth with dashes, the check boxes of a multiple field are
indented), instead of by last change.

**New classifications** start sorted by hand (flat) or as a tree (hierarchical) instead of by date, so they can
be ordered from the first day. The collections list marks a classification.

**Term pages.** The page of a term is its entry page, plus the list of the published entries that are tagged
with it **or with a term below it**. It reuses the `entry` template and fills `view.list`: no new template name,
so no change to the theme schema; a theme that prints `view.list` on an entry page shows it, and one that does
not shows the term as any entry. The demo theme (React and templ, checked against each other by the goldens)
prints it under the term's content. The list holds at most 50 entries, newest change first, across every
collection that has a URL pattern and a top-level reference field to the classification; a field inside a group
or a repeater is not looked at. In a tree the term and its first 19 descendants are gathered (the filter grammar
allows 20 conditions), found by reading at most 500 terms. The Markdown form of the page is the term's content
alone. The page's cache tags include `collection:<handle>` of every collection read, so publishing,
unpublishing or deleting an entry there renews it.

## Consequences

- One route, two fields on the collection resource and one field-listing method on the content service
  (`ReferenceFields`, read by the renderer through an optional interface, so a `Content` without it shows terms as
  plain entries). All additive: `v1` stays.
- A term page costs one query per referring collection and, for a tree, up to five reads of the classification;
  it is cached like any page.
- A term page is not shown in the preview of a draft term (the preview builds the entry only).
- Not done: a term page template of its own per classification (`term/<handle>`), pagination of a term page,
  terms in a group or a repeater, a page for a term with several URL patterns, inline creation of a term from the
  picker, a "copy the published parent" shortcut so that moving a term also publishes it (the editor publishes
  it as any entry).
- **Owner decisions**: whether a parent change should publish at once (it does not: it follows the entry's
  workflow); whether agents should ever be allowed to place entries (they are not).

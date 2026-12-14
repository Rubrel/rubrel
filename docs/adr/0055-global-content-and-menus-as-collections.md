# 0055. Global content and menus are collections holding one entry per locale

- Status: Proposed
- Date: 2026-12-14
- Deciders: Olivier
- Target version: MVP
- Source: F-CONT-07
- Refines: [0050](0050-content-model-compiled-into-the-schema.md), [0013](0013-permission-and-token-model.md), [0038](0038-rendering-interface-pure-engines-over-a-resolved-view.md)

## Context

F-CONT-07 asks for global content (single forms) and menus (trees of internal or external links).
ADR 0050 planned that both follow the path of collections. A menu or a global appears on every page, so
what it says must be published like any content, and a change must reach cached pages (ADR 0012).

## Decision

- **A kind of collection.** A collection is a set of entries, a `global` or a `menu`, chosen at creation.
  A global or a menu holds one entry per locale: its slug is the collection's handle, so the existing
  unique index of slugs refuses a second one. No new table and no database migration. Permissions,
  revisions, publication, audit and the generated MCP tools are those of any collection.
- **A global** has the fields its collection gives it, edited with the field editor.
- **A menu** has fixed fields (`core/content/menu.schema.json`): items with a label and either an address
  (`http`, `https`, `mailto`, `tel`, a path of the site or an anchor) or an entry, three levels deep, 50
  per level. Its schema cannot be revised. A link to an entry may only point to a collection with a URL
  pattern. It counts in "used in", so deleting a linked entry asks first.
- **Grants.** Creating one gives site administrators everything, and managing editors, editors and
  agents read only, after the roles of the functional specification. Creating one takes `schema.manage`.
- **Themes** declare, per template, the `menus` and `globals` they load, by handle. The view holds the
  published copy of each in every mode, previews included. Links take the address and title of the
  linked entry's published copy; an offline one is left out, or stays as a heading over its sub-links.
  A missing menu or global is silently left out. The Markdown of a page is its content only.
- **Cache.** A page records the menu or global, its entry and every linked entry as tags, so publishing
  any of them purges it.
- **API.** `GET /menus/{menu}` answers the published menu with its links resolved, for a front end of its
  own; it leaves out links into collections the caller may not read. Everything else goes through the
  entry routes.

## Consequences

- A global and a menu share the handle space of collections, so `footer` cannot be both: the demo theme
  takes its footer text from the global `site`.
- Editing one is reserved to `entries:<handle>.*`; an administrator widens it in the roles screen.
- Editing is by locale through the API; the admin edits the default locale only, until entries have
  translations.
- A menu shows on the site once published; publishing one purges every page that shows it.

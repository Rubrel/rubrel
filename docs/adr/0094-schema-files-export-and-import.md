# 0094. Schema files: export and import

- Status: Proposed
- Date: 2026-12-27
- Deciders: Olivier
- Target version: v1.0
- Source: F-CONT-02, F-CONT-03, F-CONT-09; ADR 0050, 0052, 0053
- Refines: [0003](0003-hybrid-content-schema-versioned-in-db-exportable-to-files.md)
- Migration: none

## Context

ADR 0003 stores the content model in the database, versioned, and wants it exportable to files so that developers
follow it in Git. Nothing exported it: carrying a model from a development site to production meant doing it again
by hand.

## Decision

**One JSON file per definition**, named by its handle: `collections/<handle>.json` and
`field-sets/<handle>.json`. Blueprints are part of the model of their collection (ADR 0050).

- A collection file holds the settings and the **model as written**, field sets by reference. A collection whose
  schema was written by hand has that `schema` instead; a menu has neither, its fields are fixed.
- **The same schema gives the same bytes.** Files are sorted by path, members have a fixed order, and there is no
  version, date, author or grant in them. A diff in Git is a change of the model and nothing else.
- Entries, roles, media libraries, languages and theme settings are not in the files.

**Two routes, one permission.** `GET /api/v1/schema/files` returns `{"files": [{"path", "content"}]}`;
`POST /api/v1/schema/files` takes the same list. Both need `schema.manage`, which MCP and agent tokens never hold
(ADR 0013). Content travels as text so that the client writes the bytes it received. The server never touches a
working copy: reading and writing the files is the client's part. An import may weigh 8 MiB; other requests stay
at 1 MiB.

**An import is one transaction**, under the lock of schema changes, through the code that already publishes them:

- What is the same is left alone: importing an export writes nothing, not even a version. Models are compared, not
  the schemas they compile to, so an upgrade of Rubrel does not make every file a change.
- A changed field set republishes every collection that includes it, whether or not the files hold it.
- **A change that would lose stored data is refused** (409, naming the values), as anywhere (F-CONT-09), and then
  nothing at all is written. `migrations`, by collection, say what becomes of the data.
- `dry_run` answers what would be created, changed, left and missing, and the impact on stored entries. It runs the
  real import and rolls it back, so it cannot disagree with it.
- **An import deletes nothing.** Definitions of the site that no file describes are listed as `missing`.
- What a collection holds (`kind`, `classification`) cannot change, as in the API.
- A file is read strictly: an unknown member, an unexpected path or a second file for a handle is refused.

**Audit.** Each definition written has its own line (`collection.create`, `collection.update`, `schema.update`,
`fieldset.create`, `fieldset.update`), marked `import: true`. New collections give the default roles their grants
(ADR 0053), never wider than what the person importing holds.

## Consequences

- `content.SchemaChange` can now create a definition and change a collection's settings, so that everything shares
  one transaction; the paths that existed are unchanged.
- The last import wins: files carry no version, so an import replaces a change made in the admin since the export.
  The dry run shows it, and the version replaced stays in the history, from where it can be published again.
- A renamed handle is a new definition; the old one is `missing`.
- Not done: a command that reads and writes a folder, an admin screen, removing definitions, locking a schema
  declared by a module (ADR 0003, lane F).
- **Owner decision**: whether production should refuse schema changes made in the admin once a team manages the
  schema in Git. Both ways of working stay open.

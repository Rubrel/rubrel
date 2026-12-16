# 0078. Indexed fields, manual and tree order, include and duplicate files

- Status: Proposed
- Date: 2026-12-15
- Deciders: Olivier
- Target version: MVP
- Source: F-CONT-01, F-CONT-05, F-CONT-08, F-MED-05
- Refines: [0011](0011-api-query-grammar-and-error-format.md), [0050](0050-content-model-compiled-into-the-schema.md)
- Migration: 0014

## Context

The code audit found four things that were stored or promised but did nothing. The `indexed` flag of a field
created no index and sorting on a data field was always refused. The `manual` and `tree` sort modes of a
collection changed only a JSON-LD type. `include` was refused for every path. The media library stored the
SHA-256 of each file and never compared them.

## Decision

**Indexed fields.** A field marked indexed in a blueprint, at the top level of the entry and holding one
scalar (text, number, integer, boolean, date), can be sorted on (`sort=title`, `sort=-seats`), in both
directions, with a cursor. A group, a repeater, a field with several values or a field inside a group
cannot: they stay `not_sortable`. A missing value counts as JSON null, which sorts before every other value.
Sorting is correct whether or not the index exists yet: the index only makes it fast.

**The index is an expression index, not a generated column.** Technical.md planned a generated column. A
stored one rewrites the whole table under an exclusive lock when it is added, a virtual one cannot be
indexed, and one column per field of every collection would pile up in a table all collections share. Two
B-tree indexes per field are built instead, on `coalesce(data #> path, 'null')` for the working copy and on
the same expression of `published_data` for what the public reads. Both start with `collection_id`, are
partial (`deleted_at IS NULL`, plus `published_revision IS NOT NULL` for the published copy) and end with
the entry ID, which is the tie-breaker of every sort.

**How they are built.** `CREATE INDEX CONCURRENTLY` cannot run in a transaction, and the migration runner
applies every migration in one. Indexes also follow the schemas, which a migration cannot know. So migration
0014 creates none; the application builds them (`Service.SyncIndexes`):

- after a schema is created or revised (`content.WithIndexSync`, on in the server), in the background, once
  the schema lock is released, so saving a schema never waits;
- at server start, in the background, which also catches up a database restored from a backup;
- under an advisory lock, so two instances do not build the same index.

The synchronization is idempotent: it builds the missing indexes, drops the ones of fields no longer
indexed or of deleted collections (`DROP INDEX CONCURRENTLY`), and drops and rebuilds an index left invalid
by an interrupted build. Index names start with `entries_ix` (`entries_ixd_<collection>_<digest>`,
`entries_ixp_...`); the down script of 0014 removes everything under that prefix. A build waits for the
transactions that were open when it started, so on a busy site it can take a moment to begin; writes are
never blocked. The DDL text is the one place where SQL is not constant: it holds quoted identifiers and a
quoted literal made from a model key (letters, digits, `_`, `-`) and an integer, never client input.

**The sort expression must be the index expression.** The listing orders by the same
`coalesce(e.data #> $path, 'null')` and constrains `e.collection_id` to a subquery of the handle, which the
planner reads as a constant. Without that second part the join on the handle keeps it from an index that
starts with the collection. After five executions PostgreSQL may switch a prepared statement to a generic
plan, which cannot read an expression index, but it keeps the custom plan while that costs less, and it does
by a wide margin; the test runs a statement eight times on one connection and checks the plan.

**Manual and tree order.** `entries.sort_position` (migration 0014, `integer NOT NULL DEFAULT 2147483647`):
a constant default is stored in the catalog, so adding it does not rewrite the table. The default means "not
placed": placed entries come first by position, the others after them, oldest first.

- `Service.Reorder(collection, ids)` gives the listed entries the positions 1, 2, 3, all or none, audited. It
  needs the update permission over every entry of the collection (not the own scope). It is a capability
  `<collection>.reorder` on the API only: the order of a site is an editorial choice, so neither MCP, nor the
  palette, nor agents get it. A collection sorted by date refuses it.
- With no `sort` parameter a collection lists by its mode: `-created_at` (date), `_position` then
  `created_at` (manual), `_tree` (tree). `_position` and `_tree` can be asked for in any collection. Their
  names start with an underscore, which no data field can, so they never shadow a field.
- The tree order is depth first: a parent, then its children, each level by position then creation time. It
  is a recursive query over the collection (at most 100 levels), so its cost grows with the whole collection
  rather than the page: fine for the thousands of pages of a site, to revisit past a hundred thousand. An
  entry whose parent is deleted, or offline in the published copy, starts a branch of its own. `_tree`
  stands alone: it cannot be combined with other keys. Its cursor names the last entry; if that entry is
  deleted between two requests the next page is empty.
- In a tree, `Reorder` takes the children of one parent: positions order siblings.

**Include.** `include=author,author.company` loads the entries that reference fields lead to: a path is a
list of top-level reference fields, each the field of an entry the previous one points to, at most 3 deep, 10
paths per query. A path through a polymorphic field continues through any target that has the next field.
Media fields are not relations: files are read through the media API. The page stays as it is; the entries
come once each in a top-level `included` list, in the order they are met, one query per path and level. Each
is read as the caller reads its collection: its permission (own scope included), the published copy for a
public token, hidden fields removed; one the caller may not read is left out, not an error. A reference field
the caller may not read is not a relation (`unknown_relation`, as an unknown field). A page that leads to
more than 1,000 entries is refused (`include_too_large`). The theme manifest's `include` for templates is
still refused: it needs the renderer to carry them, which is not part of this change.

**Duplicate files.** An upload is never refused for having the bytes of another file. The asset carries
`duplicates`, the IDs of up to ten other files with the same SHA-256, read with it (the existing index on
`sha256` serves the lookup): in the upload response (`Rubrel-Duplicate-Of` header), when read, and in the
list, which takes `duplicates=true`. Choosing between copies is an editor's call.

## Consequences

- Migration 0014 is cheap on a populated table (a catalog change and one index on a column that is constant
  at that point). Its down script drops the column, its index and the application's indexes.
- Writes to a collection with indexed fields pay two more index updates per field.
- The query grammar gains `_position`, `_tree`, `included` and `include_too_large`: additive, so `v1` stays.
- Not in this change: term screens and a term picker (F-CONT-06), the `entry_relations` table (the reverse
  scan is still JSONB containment), the admin screens to reorder entries.

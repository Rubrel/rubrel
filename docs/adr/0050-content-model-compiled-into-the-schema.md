# 0050. Content model compiled into the schema, and guarded schema changes

- Status: Proposed
- Date: 2026-12-14
- Target version: MVP
- Source: F-CONT-01 to F-CONT-09; ADR 0003, 0004, 0019

## Context

The admin must model content without writing code: typed fields with settings, blueprints, reusable field sets, references, classifications, globals and menus. ADR 0004 and AGENTS.md require a single schema, and F-CONT-09 requires every change to be versioned, undoable and refused when it would lose data.

## Decision

**One document.** A content model (blueprints made of fields) is compiled by `core/model` into the JSON Schema that validates entries, and recorded inside it under `x-rubrel-model`. Validation reads standard keywords only; forms and the field editor read the model. A schema submitted with an annotation it was not compiled from is refused. A hand-written schema has its model derived; a property no field type describes exactly stays "custom" and is kept as written.

**Field types** are the F-CONT-04 list. Each has its schema (`core/model`), stores plain JSON, is validated by that schema, is returned as stored by the API, and takes its label and help from `title` and `description`. Required, default, conditional display (`if`/`then`) and limits are schema keywords. Defaults are applied by the content service on create, so every surface agrees.

**Blueprints** live in the collection's schema, so one history and one undo cover them. An entry names its blueprint in the reserved property `_blueprint` of its data; without it, it follows the first. This replaces the `blueprint` column sketched in Technical.md: the property travels with revisions, published copies and previews with no extra code, and validation stays pure JSON Schema.

**Field sets** are definitions of their own; a set includes no other set. A collection's schema includes their fields and records them (`x-rubrel-sets`), so every stored revision is self-contained. Changing a set publishes a revision of every collection that includes it, all or none; a change that would lose data is refused as a whole, and the data is first renamed or dropped in the collections.

**Guard.** A schema change locks the definition, reviews every stored copy of its entries (working, published and scheduled), and is refused when a value that the current schema accepts would be rejected or left without a field. A missing required value is not a loss: it is reported, and asked at the next save. Explicit migrations (rename, drop, fill the default) rewrite the data in the same transaction, leave a `migration` revision, and copy the field rules of a renamed field to its new key. A planned revision is never rewritten: the schedule must be cancelled first. Entries in the trash never stop a change. Schema changes are serialized by an advisory lock; entry writes take a share lock on the definition.

**References** are entry IDs (one, or a list), limited to the collections the field names. A write is checked for the references it adds (the target exists, is of an allowed collection and may be read by the caller); those already stored, and those a restored revision brings back, are kept. "Used in" is read from the entries themselves with indexed JSONB containment, so it cannot drift from the data; no `entry_relations` table yet. Deleting a referenced entry needs a confirmation.

**Classifications** are collections, so they reuse permissions, publication, revisions and the editor: a term is an entry, attached to a collection by a reference field. A collection whose `parent` field is a single reference to itself is a tree, and a move that would close a loop is refused. This replaces the `terms` table sketched in Technical.md.

**Globals and menus** (not built yet) are meant to follow the same path: a global is a collection with one entry per locale, a menu a collection with a fixed tree of links.

## Consequences

- The review loads every entry of the changed collections: fine for the MVP, to be batched or queued for large sites.
- Permissions on terms use `entries:<handle>.*`; the `terms:` resource of ADR 0013 stays unused.
- "Indexed" is recorded in the model; promoting it to a database index is left to a later change.
- Localizable or shared fields wait for multilingual entries.

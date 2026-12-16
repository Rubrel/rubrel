# 0053. Default grants, media fields and who sees a collection

- Status: Proposed
- Date: 2026-12-14
- Deciders: Olivier
- Target version: MVP
- Refines: [0013](0013-permission-and-token-model.md), [0049](0049-media-library-uploads-renditions-and-serving.md), [0050](0050-content-model-compiled-into-the-schema.md)

## Context

There is no wildcard grant (ADR 0013): a new collection was writable by technical administrators alone.
Reading the collections asked for `schema.read`, which no other default role holds, so an editor could
not open the admin's content screens at all. The content model and the media library did not know each
other.

## Decision

- **Default grants.** Creating a collection gives the default roles their grants on it, after the roles
  table of the functional specification: administrators and managing editors do everything; editors
  create, and read and change their own; agents read and draft. On a classification, editors and agents
  only read. No grant is wider than what the creator holds. Deleting a collection takes them back. The
  grants are written in the audit line of the creation.
- **Who sees a collection.** Whoever may read a collection's entries may list it and read its fields,
  without `schema.read`. Hidden fields stay hidden, and the schema's source is for those who manage it.
- **Media fields.** The model has a `media` type holding asset IDs, optionally images only. A write
  is checked against the library with the writer's own permission to read it, and a file held by a
  field counts as used.

## Consequences

- Collections that existed before receive no grant: an administrator grants them in the roles screen,
  which names the collections no role for people holds anything on. No migration backfills them: it
  could not tell a collection nobody granted from one whose grants were removed on purpose.
- Themes do not render fields outside the document: a media field is data of the API.
- A classification is marked when it is created.

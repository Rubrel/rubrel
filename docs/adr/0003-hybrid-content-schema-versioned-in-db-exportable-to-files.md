# 0003. Hybrid content schema, versioned in the database and exportable to files

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP
- Source: `docs/DECISIONS.md`, `Foundation › Content model`

## Context

The schema must be editable from the admin and tracked in Git by developers. Statamic inspires the approach, but without flat files.

## Decision

The schema is stored in the database, versioned, declarable in Go by modules and exportable to files.

## Consequences

- Tables `schema_definitions` and `schema_revisions`; every change can be undone (F-CONT-09).
- A schema declared by a module is locked in the admin.

# 0027. Search: PostgreSQL and pgvector, Bleve or Meilisearch CE

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP
- Source: `docs/DECISIONS.md`, `Editing and rendering › Search`

## Context

Search must be hybrid (keywords and meaning) and hold up on large sites.

## Decision

Bleve or Meilisearch CE for full text, pgvector for meaning.

## Consequences

- `SearchIndex` interface; PostgreSQL by default, Meilisearch as a module.
- The choice between Bleve and Meilisearch remains open.

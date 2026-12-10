# 0002. Single PostgreSQL: JSONB, full text and pgvector

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP
- Source: `docs/DECISIONS.md`, `Foundation › Database`

## Context

The content model is flexible: adding a field must not change the database. Search must cover keywords and meaning.

## Decision

PostgreSQL is the only database: entries in JSONB in a generic table, native full text, pgvector for semantic search.

## Consequences

- No table per content type; "indexed" fields promoted to generated columns.
- pgvector is available on request at Clever Cloud (support ticket).
- Integration tests use PostgreSQL + pgvector (testcontainers-go).

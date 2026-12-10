# 0018. Valkey for cache and queues

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP
- Source: `docs/DECISIONS.md`, `Foundation › Cache and queues`

## Context

We need a full-page cache, locks and queues. Redis changed its license.

## Decision

Valkey, Redis-compatible, under the BSD license.

## Consequences

- Full-page cache invalidated by tags on publishing.
- Integration tests with Valkey (testcontainers-go).

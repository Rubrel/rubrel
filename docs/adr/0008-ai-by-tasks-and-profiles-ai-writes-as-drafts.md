# 0008. AI organized by tasks and profiles; AI writes as drafts

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP
- Source: `docs/DECISIONS.md`, `API and AI › AI`

## Context

AI needs are varied (writing, translation, vision, embeddings, classification, checking, help) and providers change quickly. AI must never publish.

## Decision

AI is organized by task, with configurable model profiles, behind a multi-provider gateway (Bifrost). AI writes are made as drafts only.

## Consequences

- `TaskRunner` interface; cost, duration and result logged; budget per site.
- Outputs validated against a JSON Schema.
- Sensitive zone: human review required.

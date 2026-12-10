# 0005. Huma for the public API, isolated behind our layer

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP
- Source: `docs/DECISIONS.md`, `API and AI › Public API`

## Context

The public API must be described in OpenAPI 3.1, kept up to date with every schema change, and serve headless front ends and generated SDKs.

## Decision

The public API is served with Huma (MIT), which generates the OpenAPI 3.1. REST and webhooks in the MVP; GraphQL later.

## Consequences

- The TypeScript client is generated from the OpenAPI, never written by hand.
- oasdiff gate: no breaking change in `v1`.
- Huma goes through the service layer, never directly to the database.

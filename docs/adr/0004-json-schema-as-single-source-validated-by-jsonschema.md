# 0004. JSON Schema as the single source, validated by santhosh-tekuri/jsonschema

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP
- Source: `docs/DECISIONS.md`, `API and AI › Validation`

## Context

AGENTS.md sets the "single schema" rule: the admin, the API, validation, help and MCP tools derive from the same model. We need a validation library that complies with JSON Schema 2020-12 and has a compatible license.

## Decision

The content model is described in JSON Schema; validation on the Go side uses santhosh-tekuri/jsonschema (Apache-2.0).

## Consequences

- No validation rule is copied by hand into a layer: it is derived or generated.
- The library is isolated behind a validation interface.

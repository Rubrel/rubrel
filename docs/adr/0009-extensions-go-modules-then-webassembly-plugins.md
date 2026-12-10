# 0009. Extensions: Go modules, then WebAssembly plugins (wazero)

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP / after v1.0
- Source: `docs/DECISIONS.md`, `Editing and rendering › Extensions`

## Context

The CMS must be extensible from the MVP without compromising security, and must later accept isolated third-party code.

## Decision

Compiled Go modules in the MVP; isolated WebAssembly plugins (wazero, capability manifest) later.

## Consequences

- The core is itself written as a set of modules using the public extension API.
- WASM execution is a sensitive zone.
- Licenses checked on 2026-12-10: wazero Apache-2.0; Extism (core and Go SDK `github.com/extism/go-sdk`) BSD-3-Clause. Go SDK v1.7.1 is written in pure Go on top of wazero (v1.9.0); all its dependencies are on the ADR 0010 allowlist. Whether to use Extism on top of wazero remains to be decided by an ADR (after v1.0). Point of attention: the latest published SDK release dates from March 2025.

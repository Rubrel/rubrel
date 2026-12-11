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
- **Licenses checked on 2026-12-11: BSD-3-Clause** for Extism, from the `LICENSE` files of the GitHub repositories and pkg.go.dev. The Go SDK is the `github.com/extism/go-sdk` module, hosted at `github.com/extism/go-sdk` (latest version v1.7.1, tagged 2025-03-02, GitHub release of 2025-03-19), copyright Extism. The runtime is hosted at `github.com/extism/extism` (v1.42.0 of 2026-12-05), copyright Dylibso, Inc. The Go SDK does not use that runtime: it is written in pure Go on top of wazero (`github.com/tetratelabs/wazero` v1.9.0, Apache-2.0). Its other dependency modules are all on the ADR 0010 allowlist: Apache-2.0 (`dylibso/observe-sdk`, `tetratelabs/wabin`, OpenTelemetry protos), BSD-3-Clause (`ianlancetaylor/demangle`, `pmezard/go-difflib`, `google.golang.org/protobuf`), ISC (`davecgh/go-spew`), MIT (`gobwas/glob`, `stretchr/testify`) and MIT plus Apache-2.0 (`gopkg.in/yaml.v3`).
- Point of attention: the Go SDK has had no release since March 2025, while the runtime is still released.
- Extism is not added to the repository. Whether to use it on top of wazero remains to be decided by an ADR (after v1.0).

# 0045. MCP server: surface, permissions and limits

- Status: Proposed
- Date: 2026-12-14
- Target version: MVP (POC criterion: an entry is read through MCP and a draft is created)
- Source: F-IA-02, F-IA-03, F-IA-06; ADR 0008, 0013, 0014, 0016, 0020, 0024

## Context

ADR 0020 picks the official Go SDK and the stateless 2026-07-28 specification; ADR 0014 wants tools generated
from the capability registry. This ADR records what building the first surface required.

## Decision

### Transport

- `github.com/modelcontextprotocol/go-sdk` v1.9.1 (Apache-2.0, with older contributions under MIT: both allowed
  by ADR 0010). It implements 2026-07-28; no fallback was needed. Earlier versions it still speaks are served
  too, statelessly, since most clients are not on the latest one.
- Streamable HTTP at `/mcp`, stateless, JSON responses, no session, no server-initiated stream. Only the tool
  methods and what reaches them are answered. Tool lists are marked `cacheScope: private`: they depend on the
  token.
- Only `core/mcpserver` imports the SDK.
- Off unless `RUBREL_MCP=on`: serving it sends content to the AI provider behind each client (F-IA-05).

### Capabilities

- `core/entrycapability` declares, per collection, `list`, `get`, `createDraft` and `updateDraft`; the registry
  is rebuilt when collections appear, disappear or are renamed. The MCP server declares no tool.
- Listing collections spans several permissions. The registry gains `OrAllowedBy`: any one of several
  permissions of the same resource and action grants the capability, and its handler returns only what the
  caller holds. ADR 0013 bars tokens from `schema`, so the schema of a collection is given to whoever holds a
  permission on its entries (F-IA-03), rather than under `schema.read` as in the REST API.
- The field descriptions of `data` are not copied into tool input schemas: they would be shared by callers
  with different field rules, and a collection schema's local `$ref` would not resolve there. The collection
  listing returns the schema, and the content service validates against it.

### Permissions

- A personal or agent token is required, including where the REST API is open for development. Public read
  tokens are refused: entries have no published state yet to restrict them to.
- MCP refuses publish, delete, users, settings, schema, extensions and styles for every token kind, personal
  included.
- Hidden fields are removed from data, Markdown, titles, schemas and validation errors; restricted fields
  cannot be written; an update keeps their stored values. Lists take no filter, which could reveal a hidden
  value.
- An `own` scope allows creation only: entries record no author, so ownership cannot be checked.

### Writes and traceability

- A write is a draft. Only a draft is updated (`editableByAI`, the seam for the publication workflow), with
  the `updatedAt` the client read, so that a change made in between is not overwritten.
- Every tool call is in the audit log with `ai: true` and the surface; a write is logged before it runs (no
  log, no write) and after, with the names of the fields written. A read that cannot be logged is not answered.
  This is the record of what AI wrote per entry (ADR 0024). Marks on the entry and on blocks, and a diff to
  approve, are not built.

### Limits

- 1 MiB per request; per address and per token rate limits; progressive lockout after refused tokens, except
  for loopback addresses, where it would let one client lock out all those behind a local proxy.
- A request with an `Origin` header outside the configured list is refused; the SDK's loopback `Host` check
  stays on.

## Consequences

- The number of tools grows with the number of collections, four each. If that weighs on clients, per-collection
  tools can give way to a collection argument, which needs a registry permission taken from the input.
- Limits are per process until Valkey holds them (ADR 0018).
- The audit line written before a write and the write are two transactions: after a crash in between, the log
  shows a `requested` line with no outcome.
- The status check of an update and the write are not one transaction either: the publication workflow must
  make the write conditional on the status.
- Clients that need OAuth discovery cannot connect. Behind a proxy, client addresses are the proxy's until a
  trusted forwarding header is configured.

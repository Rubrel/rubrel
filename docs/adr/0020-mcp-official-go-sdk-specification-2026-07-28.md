# 0020. MCP: official Go SDK, 2026-07-28 specification

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP / v1.0
- Source: `docs/DECISIONS.md`, `API and AI › MCP`; `Capabilities, skills and agents › MCP`

## Context

Rubrel exposes a native MCP server, and the admin assistant can call MCP servers.

## Decision

Official MCP SDK for Go. Target: the 2026-07-28 specification (stateless core). In the MVP: reading and drafts. In v1.0: MCP Apps to approve drafts from Claude or ChatGPT.

## Consequences

- MCP tools are generated from the capability registry (ADR 0014), with the token's permissions.
- Writes create drafts (ADR 0008).

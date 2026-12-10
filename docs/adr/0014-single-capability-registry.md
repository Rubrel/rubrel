# 0014. Single capability registry

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP
- Source: `docs/DECISIONS.md`, `Capabilities, skills and agents › Capability registry`

## Context

The same action can be exposed by the API, MCP, the ⌘K palette, agents and WebMCP. Declaring it by hand for each surface would multiply discrepancies in permissions and validation.

## Decision

Every exposed action is declared once in a typed registry, modeled on the WordPress Abilities API. MCP tools, the ⌘K palette, agents and WebMCP are generated from it.

## Consequences

- A tool is never declared by hand for a given surface.
- Each capability emits its events and accepts its interceptors.
- To be detailed before the POC (registry shape, typing, generation).

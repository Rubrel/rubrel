# 0015. Site skills in the Agent Skills format, stored as versioned entries

- Status: Accepted
- Date: 2026-12-10
- Target version: v1.0
- Source: `docs/DECISIONS.md`, `Capabilities, skills and agents › Site skills`

## Context

Editorial guidelines, tone, SEO and procedures must guide the assistant and the agents in a traceable way.

## Decision

Site skills are SKILL.md files stored as versioned entries, applied by the assistant and exposed over MCP.

## Consequences

- A site skill contains no executable script and references only capabilities from the registry (ADR 0014).

# 0016. Site agents: dedicated role, mandatory draft, log

- Status: Accepted
- Date: 2026-12-10
- Target version: v1.0
- Source: `docs/DECISIONS.md`, `Capabilities, skills and agents › Site agents`

## Context

Agents must be able to work on the site without any risk of unwanted publishing or deletion.

## Decision

An agent = dedicated role + skills + capabilities + budget + triggers. Its result is always a draft; every run is logged.

## Consequences

- An agent can neither publish, nor delete, nor change settings or permissions.
- Append-only `agent_runs` table; "agent guardrails" gate in the harness.

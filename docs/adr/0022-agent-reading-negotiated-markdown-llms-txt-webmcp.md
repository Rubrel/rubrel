# 0022. Agent reading: negotiated Markdown, llms.txt, Content Signals, WebMCP

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP / v1.0
- Source: `docs/DECISIONS.md`, `Capabilities, skills and agents › Agent reading`

## Context

AI agents increasingly read public sites; serving them HTML is costly and imprecise.

## Decision

Negotiated Markdown (`Accept: text/markdown`), `llms.txt` and Content Signals in the MVP; WebMCP for theme forms in v1.0.

## Consequences

- Markdown is rendered from the block tree, not converted from HTML; `Vary: Accept` header.
- Each WebMCP tool corresponds to a public capability in the registry.

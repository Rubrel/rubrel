# 0031. v1 interface options

- Status: Accepted
- Date: 2026-12-10
- Target version: v1
- Source: `docs/DECISIONS.md`, `Admin interface › v1 options`

## Context

Clients want a dark theme, two languages, a suitable density and a little white-labeling.

## Decision

"Ink" dark theme, bilingual FR/EN, adjustable density, client customization limited to `--primary`.

## Consequences

- `--primary` is rejected if its contrast is below 4.5:1.

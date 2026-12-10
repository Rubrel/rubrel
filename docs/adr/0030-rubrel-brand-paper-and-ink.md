# 0030. Rubrel brand: paper and ink

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP
- Source: `docs/DECISIONS.md`, `Admin interface › Brand`

## Context

The admin needs a sober editorial identity, distinct from existing CMSs.

## Decision

Paper and ink, cinnabar #B8361A, Bodoni Moda (editorial), Schibsted Grotesk (interface and logo), IBM Plex Mono (data).

## Consequences

- Source of truth: `design/design-system/tokens.json`; `admin/theme/rubrel.css` is generated from it.
- Fonts under the OFL license.

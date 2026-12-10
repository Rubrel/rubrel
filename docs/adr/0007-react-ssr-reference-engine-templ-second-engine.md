# 0007. React SSR as the reference engine, templ as the second engine

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP / v1.0
- Source: `docs/DECISIONS.md`, `Editing and rendering › Site rendering`

## Context

Themes must be able to aim for richness (the same components as the editor's block preview) or pure Go performance; some projects already have a front end.

## Decision

Both engines, chosen by the theme: React SSR as the reference, templ as the second engine, plus headless mode.

## Consequences

- The core exposes a rendering interface.
- Each block has one rendering per engine, checked by cross-rendering tests (identical normalized HTML).
- React SSR requires a Node runtime for server rendering.

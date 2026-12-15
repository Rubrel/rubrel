# AGENTS.md — Rubrel

Instructions for every code agent (Claude Code, Codex, etc.) and every human who contributes.
Read this file in full before the first change.

## The project in one sentence

A CMS in Go (Laravel Go, PostgreSQL JSONB + pgvector, Valkey) with a React admin (Inertia + shadcn/ui),
a single block editor (Tiptap on ProseMirror) for all content, a REST API described in OpenAPI 3.1 (Huma)
and a native MCP server. Core license: MIT.

## Skills

Developer skills are in `.agents/skills/` (Agent Skills format): `rubrel-collection`, `rubrel-block`, `rubrel-theme`,
`rubrel-module`, `rubrel-harness` and `rubrel-wordpress-migration`. Read the one that matches the task before
starting. The project template (`templates/project/`) ships them with an `AGENTS.md` for sites built on Rubrel
(F-IA-08, ADR 0021). A test keeps them accurate: a skill may not name a file that does not exist.

## Two rules that override everything

1. **A single schema.** The content model is described in JSON Schema. The admin, the API, validation,
   contextual help and the MCP tools derive from it. Never duplicate a validation rule or
   a field definition by hand in a layer: derive it from the schema.
2. **Nothing is merged without a green harness.** Tests, lint, security analysis, licenses, performance,
   accessibility: every gate must pass. Never disable, bypass or weaken a
   gate to get a change through; report the blocker instead.

## Working

- Start from a specification in `docs/specs/` and cite its identifier (`F-CONT-03`, etc.) in the PR
  and in the tests that cover it.
- One change = one small PR, with its tests. The test is written before or with the code, never after the fact.
- Every new architecture decision goes through an ADR (`docs/adr/NNNN-title.md`) reviewed by Olivier.
- Isolate third-party building blocks (Laravel Go, Huma, Tiptap, imgproxy…) behind our own interfaces:
  Laravel Go is in beta, its APIs may change.
- Dependencies: only MIT-compatible licenses (MIT, Apache-2.0, BSD, ISC, MPL-2.0, PostgreSQL).
  No GPL/AGPL dependency in the distributed product (example: driver.js yes, Shepherd no).

## Code style: the Laravel spirit, in idiomatic Go

Details in the project dossier, Technical tab, "Code principles" section.

- **Code that speaks**: fluent, expressive APIs (`content.Query(ctx, "articles").Published().Latest().Paginate(20)`),
  names that state the intent, no boolean argument when two methods would be clearer.
- **Convention over configuration**: good defaults; the common case fits on one line.
- **Idiomatic Go, no magic**: explicit errors returned at the final call of a chain, `context.Context`
  as the first argument, no hidden global state or facades that hide dependencies, code generation
  rather than reflection.
- **DRY**: a single source per rule (schema, tokens, translations); generate rather than copy; rule of
  three before abstracting; duplicates detected by `dupl` (Go) and `jscpd` (front end), blocking threshold in CI.
- **Language** (ADR 0036): everything in the repository is written in English: documentation, ADRs, specs, code,
  comments, commit messages, PR titles and descriptions, CI messages. The product UI is English by default; other
  languages come through i18n.
- A comment explains the why, not the what.

## Sensitive zones: human review required

Authentication and sessions, permissions and roles, data migrations, extension execution (WASM),
calls to AI providers and sending data outside, handling of uploaded files,
anything that touches publishing.

## AI in the product

- Every exposed action (API, MCP, ⌘K palette, agents, WebMCP) goes through the **capability registry**:
  the capability is declared once, never a tool written by hand for a given surface.
- Site agents act with the permissions of a dedicated role and can neither publish, delete,
  nor change settings or permissions.
- What AI produces (assistant or agent) is recorded as such, per entry and per block (AI Act).

- AI never writes directly to published content: it creates drafts or suggestions, with a diff.
- No data is sent to an AI provider that the administrator has not configured and accepted.
- Every AI action is logged and counted against the site's budget.

## Admin interface

- Visual source of truth: `design/design-system/` (read its `README.md`). Mockups: `design/mockups/`.
- **shadcn/ui first**: use an existing component (shadcn, Radix, cmdk) before writing one.
  No new UI library without an ADR.
- Colors, radii, spacing: only through the variables in `rubrel.css`, never a hardcoded value.
- Forbidden by the brand guidelines: gradients, glass effects, neon, emoji, ✨ sparkles for AI, purple,
  cards with a colored left border. A colored left rule never has a rounded corner.
- AI is signaled by the asterism ⁂ and the `assist` color (Prussian blue), never by a sparkle.
- Accessibility RGAA 4 / WCAG 2.2 AA: real `<button>`, `<a>`, `<label>`; contrast 4.5:1 minimum;
  full keyboard navigation.
- Interface text in English by default, other languages (French uses the formal *vous*) through the translation
  files: no hardcoded string.

## Writing

- Commit messages in English (see the language rule above).
- Commit messages: imperative, one summary line, spec reference.

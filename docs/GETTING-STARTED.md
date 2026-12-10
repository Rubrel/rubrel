# Getting started — from POC to alpha

Recommended order. Each step ends with a verifiable criterion; do not move to the next one without it.

## Week 0 — prepare

- [x] Create the repository in RuBee's name, MIT license, `AGENTS.md` at the root: [github.com/Rubrel/rubrel](https://github.com/Rubrel/rubrel), with `main` protected (pull request and CI gates required).
- [ ] Export the project dossier and the study as Markdown into `docs/specs/`.
- [ ] Convert `docs/DECISIONS.md` into numbered ADRs in `docs/adr/`.
- [ ] Check trademark, domain, licenses of Laravel Go and Extism.

## Step 1 — harness before code

Criterion: an empty PR passes every gate, a PR that breaks a test is blocked.

- [ ] CI: Go build, `go test`, `golangci-lint` (including gocognit), `govulncheck`, `dupl`, dependency license check, generated code up to date (`go generate` then empty `git diff`).
- [ ] Front end: Vite build, tests (Vitest), lint, `jscpd`, accessibility check (axe) on the screens.
- [ ] PR template with mandatory spec reference.

## Step 2 — POC (validate the technical choices)

Criterion: a collection is created from the admin, an article is entered in it with the block editor (Tiptap), and it is read through the API and through MCP.

- [ ] Laravel Go + PostgreSQL: collections and entries in JSONB, versioned JSON Schema (F-CONT-01, F-CONT-09).
- [ ] Huma: reading and writing entries, generated OpenAPI.
- [ ] React + Inertia admin with `admin/theme/rubrel.css`: "Entry list" and "Article editor" screens based on the mockups.
- [ ] Block editor spike (ADR 0037): pass criteria met before the editor screen.
- [ ] Block editor (Tiptap): Markdown shortcuts, Markdown paste, `/` menu, drag handle, columns, inspector generated from a block's JSON Schema; performance measured on a 200-block page with nested columns.
- [ ] Capability registry (ADR 0014): the MCP tools and the ⌘K palette are generated from the registry.
- [ ] MCP (specification 2026-07-28): list and read entries, create a draft.
- [ ] Negotiated Markdown: a public page responds in Markdown to `Accept: text/markdown`.
- [ ] Measure: API response time, binary size, idle memory (targets in the project dossier, Harness tab).

## Step 3 — alpha (MVP scope)

Criterion: the MVP scope of the project dossier is covered and every harness gate is green.

- [ ] Block editor: groups, sections, theme blocks, list view and content-type templates.
- [ ] Media library: resumable upload, focal point, crops.
- [ ] Roles and permissions, passkeys and 2FA, audit log.
- [ ] Contextual help (help API and help keys).
- [ ] React SSR rendering and headless mode; basic SEO.

## Reference screens

Open `design/mockups/*.html` in a browser (offline, local fonts) or the `*.png` screenshots.
The clickable, commentable version is online (link in the `README.md`).

# Getting started — from POC to alpha

Recommended order. Each step ends with a verifiable criterion; do not move to the next one without it.

## Week 0 — prepare

- [x] Create the repository in RuBee's name, MIT license, `AGENTS.md` at the root: [github.com/Rubrel/rubrel](https://github.com/Rubrel/rubrel).
  - Not enforced: `main` protection (pull request and CI gates required). Since the repository became private on the GitHub Free plan, branch protection and rulesets are unavailable (the API returns 403), so nothing stops a direct push or a merge with red checks. See Step 1.
- [ ] Export the project dossier and the study as Markdown into `docs/specs/`.
  - Done: the four tabs of the project dossier (`Vision-and-functional.md`, `Technical.md`, `Agent-driven-development.md`, `Harness.md`).
  - Remains: the preliminary study is only linked from the `README.md`, not exported into `docs/specs/`.
- [x] Convert `docs/DECISIONS.md` into numbered ADRs in `docs/adr/`: ADRs 0001 to 0037, every row mapped in [`docs/adr/README.md`](adr/README.md).
- [ ] Check trademark, domain, licenses of Laravel Go and Extism.
  - Done: licenses of Laravel Go (MIT, [ADR 0001](adr/0001-laravel-go-as-application-foundation.md)) and Extism (BSD-3-Clause, [ADR 0009](adr/0009-extensions-go-modules-then-webassembly-plugins.md)).
  - Remains, for the maintainer: trademark and domain.

## Step 1 — harness before code

Criterion: an empty PR passes every gate, a PR that breaks a test is blocked.

Status: half met. Every gate runs on each PR and on `main`, and documentation-only PRs pass them all (for example PR #10). But a red gate is not blocking server-side: the repository is private on the GitHub Free plan, where branch protection and required status checks are unavailable. A PR that breaks a test shows red checks yet can still be merged; today the rule relies on AGENTS.md ("Nothing is merged without a green harness"). Options to enforce it: move the organization to the GitHub Team plan, or make the repository public. Not decided.

- [x] CI: Go build, `go test`, `golangci-lint` (including gocognit), `govulncheck`, `dupl`, dependency license check, generated code up to date (`go generate` then empty `git diff`). See `.github/workflows/ci.yml` and the `go-check` and `generate-check` targets of the `Makefile`; gocognit and dupl are enabled in `harness/golangci.yml`; coverage threshold added in PR #6.
- [x] Front end: Vite build, tests (Vitest), lint, `jscpd`, accessibility check (axe) on the screens. See the `front-check` target of the `Makefile`; screens are listed in `admin/e2e/a11y.spec.ts`; Prettier and size budgets added in PR #7.
- [x] PR template with mandatory spec reference: `.github/pull_request_template.md`, enforced by `.github/workflows/pr-spec.yml` (`make pr-check`).

## Step 2 — POC (validate the technical choices)

Criterion: a collection is created from the admin, an article is entered in it with the block editor (Tiptap), and it is read through the API and through MCP.

Status, 14 December 2026: the parts of the criterion exist (`docs/MCP.md`, "Trying the admin" in the `README.md`); this file does not record an end-to-end review by the maintainer.

- [ ] Laravel Go + PostgreSQL: collections and entries in JSONB, versioned JSON Schema (F-CONT-01, F-CONT-09).
  - Done: PostgreSQL, JSONB, versioned JSON Schema.
  - Remains: `go.mod` has no Laravel Go dependency, although [ADR 0001](adr/0001-laravel-go-as-application-foundation.md) is accepted. Either adopt it or supersede the ADR.
- [x] Huma: reading and writing entries, generated OpenAPI.
- [ ] React + Inertia admin with `admin/theme/rubrel.css`: "Entry list" and "Article editor" screens based on the mockups.
  - Done: React admin on the design tokens, with the entry list and the editor ([ADR 0046](adr/0046-admin-sessions-and-admin-app.md), proposed).
  - Remains: the ADR does not use Inertia.
- [x] Block editor spike (ADR 0037): all seven pass criteria met, recorded in the ADR.
- [x] Block editor (Tiptap): Markdown shortcuts, Markdown paste, `/` menu, drag handle, columns, inspector generated from a block's JSON Schema; performance measured on a 200-block page with nested columns (`admin/e2e/latency.spec.ts`).
- [ ] Capability registry (ADR 0014): the MCP tools and the ⌘K palette are generated from the registry.
  - Done: the registry, the MCP tools generated from it, the ⌘K palette in the admin (screens, forms, entries, media), and the routes that list and run the palette's capabilities with the caller's permissions.
  - Remains: WebMCP and modules registering their own capabilities.
- [x] MCP (specification 2026-07-28): list and read entries, create a draft ([`docs/MCP.md`](MCP.md)).
- [x] Negotiated Markdown: a public page responds in Markdown to `Accept: text/markdown`.
- [x] Measure: API response time, binary size, idle memory: [`docs/MEASUREMENTS.md`](MEASUREMENTS.md). Every target is met except idle memory after load.

## Step 3 — alpha (MVP scope)

Criterion: the MVP scope of the project dossier is covered and every harness gate is green.

- [ ] Block editor: groups, sections, theme blocks, list view and content-type templates.
  - Done: groups, theme blocks, list view, patterns.
  - Remains: content-type templates.
- [ ] Media library: resumable upload, focal point, crops.
  - Done: the core (`core/media`), the API and the library screens (search, upload, focal point, crops, usage, rights, duplicates), the media field of the entry editor.
  - Remains: several libraries and their metadata blueprint (F-MED-02), smart collections and natural-language search (F-MED-05).
- [ ] Roles and permissions, passkeys and 2FA, audit log.
  - Done: roles, permissions and tokens, the audit log, passkeys, accounts and the access screens.
  - Remains: 2FA by authenticator code.
- [ ] Contextual help (help API and help keys).
- [x] React SSR rendering and headless mode; basic SEO ([ADR 0051](adr/0051-public-site-for-search-engines-and-agents.md), proposed).

## Reference screens

Open `design/mockups/*.html` in a browser (offline, local fonts) or the `*.png` screenshots.
The clickable, commentable version is online (link in the `README.md`).

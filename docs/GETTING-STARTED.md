# Getting started — from POC to alpha

Recommended order. Each step ends with a verifiable criterion; do not move to the next one without it.

State checked on 27 December 2026. [`ROADMAP-STATUS.md`](ROADMAP-STATUS.md) holds the detail: every requirement with its
evidence, and the backlog. If the two disagree, it is the one to trust.

## Week 0 — prepare

- [x] Create the repository in RuBee's name, MIT license, `AGENTS.md` at the root: [github.com/Rubrel/rubrel](https://github.com/Rubrel/rubrel).
  - Not enforced: `main` protection (pull request and CI gates required). The repository is public, but no branch protection or ruleset is configured, so nothing stops a direct push or a merge with red checks. See Step 1.
- [ ] Export the project dossier and the study as Markdown into `docs/specs/`.
  - Done: the four tabs of the project dossier (`Vision-and-functional.md`, `Technical.md`, `Agent-driven-development.md`, `Harness.md`).
  - Remains: the preliminary study is only linked from the `README.md`, not exported into `docs/specs/`.
- [x] Convert `docs/DECISIONS.md` into numbered ADRs in `docs/adr/`: every row is mapped in [`docs/adr/README.md`](adr/README.md).
- [ ] Check trademark, domain, licenses of Laravel Go and Extism.
  - Done: licenses of Laravel Go (MIT, [ADR 0001](adr/0001-laravel-go-as-application-foundation.md)) and Extism (BSD-3-Clause, [ADR 0009](adr/0009-extensions-go-modules-then-webassembly-plugins.md)).
  - Remains, for the maintainer: trademark and domain.

## Step 1 — harness before code

Criterion: an empty PR passes every gate, a PR that breaks a test is blocked.

Status: half met. Every gate runs on each PR and on `main`. But a red gate is not blocking server-side: `main` has no branch protection. A PR that breaks a test shows red checks yet can still be merged; today the rule relies on AGENTS.md ("Nothing is merged without a green harness"). Remains, for the maintainer: require a pull request and the checks on `main`, in the repository settings.

- [x] CI: Go build, `go test`, `golangci-lint` (including gocognit), `govulncheck`, `dupl`, dependency license check, generated code up to date (`go generate` then empty `git diff`). See `.github/workflows/ci.yml` and the `go-check` and `generate-check` targets of the `Makefile`; gocognit and dupl are enabled in `harness/golangci.yml`; coverage threshold added in PR #6.
- [x] Front end: Vite build, tests (Vitest), lint, `jscpd`, accessibility check (axe) on the screens. See the `front-check` target of the `Makefile`; screens are listed in `admin/e2e/a11y.spec.ts`; Prettier and size budgets added in PR #7.
- [x] API contract, public site, Firefox and WebKit, visual regression and container image gates on each PR; load, fuzzing, ZAP and simulated failures every night (`.github/workflows/nightly.yml`, [ADR 0075](adr/0075-harness-gates-contract-browsers-nightly.md), proposed). Known gaps are in `ROADMAP-STATUS.md`, "Harness".
- [x] PR template with mandatory spec reference: `.github/pull_request_template.md`, enforced by `.github/workflows/pr-spec.yml` (`make pr-check`).

## Step 2 — POC (validate the technical choices)

Criterion: a collection is created from the admin, an article is entered in it with the block editor (Tiptap), and it is read through the API and through MCP.

Status: met. One test follows the server's side, from the admin's session to the public page, the API and MCP (`cmd/rubrel/journey_test.go`); the screens and the editor have their own (`admin/e2e/admin.spec.ts`, against a simulated API). To try it: `docs/MCP.md`, and "Trying the admin" in the `README.md`. This file does not record a review by the maintainer.

- [x] Laravel Go + PostgreSQL: collections and entries in JSONB, versioned JSON Schema (F-CONT-01, F-CONT-09).
  - The server is a Laravel Go application ([ADR 0059](adr/0059-adopt-laravel-go-now.md)); the layers still to move are in [`LARAVEL-GO.md`](LARAVEL-GO.md), section 3.
- [x] Huma: reading and writing entries, generated OpenAPI.
- [x] React admin with `admin/theme/rubrel.css`: "Entry list" and "Article editor" screens based on the mockups.
  - Built on shadcn/ui ([ADR 0086](adr/0086-admin-interface-on-shadcn-ui.md), proposed). It is a client of the API, not Inertia pages ([ADR 0046](adr/0046-admin-sessions-and-admin-app.md), proposed; owner decision O2 of `LARAVEL-GO.md`).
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

Status: not met. Two-factor sign-in is missing, compiled Go modules cannot give collections, blocks or screens yet, and the harness has known gaps.

- [x] Block editor: groups, sections, theme blocks, list view, patterns, templates and locked blocks ([ADR 0080](adr/0080-entry-templates-block-locks-and-soft-locking.md), proposed).
  - Remains from F-EDIT-01: callout, embed, video and audio blocks.
- [x] Media library: resumable upload, focal point, crops, and beyond the MVP several libraries, smart collections and rights alerts ([ADR 0090](adr/0090-media-libraries-smart-collections-near-duplicates-and-rights-alerts.md), proposed).
- [x] Search on the site and signed webhooks (ADRs [0076](adr/0076-site-search-on-postgresql-full-text-with-a-disabled-vector-hook.md) and [0077](adr/0077-signed-webhooks-and-the-outgoing-request-guard.md), proposed).
- [ ] Roles and permissions, passkeys and 2FA, audit log.
  - Done: roles, permissions and tokens, the audit log, passkeys, accounts and the access screens.
  - Remains: 2FA by authenticator code, after an owner decision on the sign-in model.
- [ ] Compiled Go modules and typed extension points (F-EXT-01 to 03).
  - Done: events, filters, interceptors, service replacement, tasks and actions, with time limits; acceptance by an administrator, the catalog and the "Extension points" screen (ADRs [0088](adr/0088-events-on-a-dispatcher-of-our-own-after-the-commit.md) and [0100](adr/0100-compiled-modules-manifest-acceptance-and-guarded-extension-points.md), proposed).
  - Remains: collections, blocks, routes, admin screens and migrations given by a module.
- [x] Contextual help: help API, help keys, site overrides and a first guided tour ([ADR 0079](adr/0079-contextual-help-served-overridden-by-the-site-with-a-guided-tour.md), proposed).
- [x] React SSR rendering and headless mode; basic SEO ([ADR 0051](adr/0051-public-site-for-search-engines-and-agents.md), proposed).

## Reference screens

Open `design/mockups/*.html` in a browser (offline, local fonts) or the `*.png` screenshots.
The clickable, commentable version is online (link in the `README.md`).

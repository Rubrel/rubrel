# Roadmap status

State of `feat/wave-three-integration` (commit `35cf512`, 15 December 2026) against `docs/specs/`. Every status was
checked in the code or the tests, not in PR descriptions. A comment, an ADR or a spec table that says "done" was not
taken as evidence; where a spec or doc is wrong today, the row says so.

- **Done**: the requirement works end to end and has a test. Limits that matter are listed in the last column.
- **Partial**: a real part exists; the last column says what is missing.
- **Not started**: no code. A mention in an ADR or a comment is not code.
- Evidence is a code path plus a test. `e2e/` is `admin/e2e/`. ADRs 0038 to 0056 are all still *Proposed*: the owner has
  not accepted them, so everything below that rests on them rests on proposed decisions.

## Summary

| Area | Done | Partial | Not started |
| --- | --- | --- | --- |
| Content (F-CONT, 9) | 7 | 2 | 0 |
| Editing (F-EDIT, 6) | 3 | 2 | 1 |
| Media (F-MED, 6) | 3 | 2 | 1 |
| Search (F-RECH, 3) | 0 | 2 | 1 |
| AI (F-IA, 9) | 0 | 5 | 4 |
| Agents (F-AGENT, 6) | 0 | 1 | 5 |
| Help (F-AIDE, 3) | 2 | 0 | 1 |
| Users (F-USR, 3) | 2 | 1 | 0 |
| I18N, SEO (F-I18N 1, F-SEO 3) | 2 | 1 | 1 |
| Extensions, import (F-EXT 3, F-IMP 2) | 2 | 0 | 3 |

The core of the **MVP content path is built**: model, entries, workflow, revisions, block editor, media, SEO and agent
reading, roles, passkeys, audit log, MCP drafts, menus and global content, palette. What the MVP scope table still lacks:
**site search, webhooks, contextual help served by the server, 2FA, compiled extension modules, content-type
templates and developer skills for project templates**. The harness is also incomplete (see "Harness"): the alpha
criterion is "every gate green", and half the gates of `Harness.md` do not exist yet.

Stale documents, to correct in a docs lane (they must not be used as status): `docs/GETTING-STARTED.md` (still says
media, passkeys, the palette and the access screens are unmerged), the "Editor chrome" table of
`Editor-Gutenberg-parity.md` (device preview, revisions, autosave, save and publish are marked *Later* but exist),
`Rendering.md` ("no entry screen passes the editor its link minter": `EntryEditor.tsx` does, and
`admin/e2e/device-preview.spec.ts` covers it).

## Content model (F-CONT)

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-CONT-01 | Done | Collections with name, handle, URL pattern, icon, sort: `core/content/service.go`, `core/api/collections.go`, `admin/src/admin/NewCollection.tsx`, `e2e/modelling.spec.ts`. `manual` and `tree` order: `core/content/order.go`, `POST /collections/{collection}/reorder`, the ordering screen `admin/src/admin/lists/Order.tsx` (buttons and Alt+arrows), `admin/e2e/admin-terms.spec.ts`, ADR 0078 and 0082 | Changing a parent from the ordering screen edits the working copy: it reaches the site when the entry is published. At most 1,000 entries are ordered from the screen. Agents never place entries |
| F-CONT-02 | Done | Blueprints: `core/model/model.go`, `core/content/schema_test.go`; the editor chooses one in `admin/src/admin/NewEntry.tsx` | |
| F-CONT-03 | Done | Field sets, edits flow to every blueprint: `core/content/fieldsets.go`, `fieldsets_test.go`, `e2e/modelling.spec.ts` | |
| F-CONT-04 | Done | All 16 types in `core/model/model.go`, one control each in `admin/src/admin/entry/FieldList.tsx`; schema derivation tested in `core/model/model_test.go` | Block-document fields reach the editor only through the rich/blocks field, tested by `e2e/editor.spec.ts` |
| F-CONT-05 | Partial | Required, default, validation, help, conditional display (`Field.When`), per-role visibility through field rules (`core/content/fieldrules.go`) | **`Indexed` is a stored flag with no effect**: no index or generated column is created (migrations 0001 to 0009 have none), and sorting on a data field is always refused (`core/content/query.go`, `CodeNotSortable`). Shared by all languages is a field setting (ADR 0091) |
| F-CONT-06 | Done | A classification is a collection with `Classification` set (flat, or a tree through `parent`): `core/content/grants.go`. Terms are entries, so no `terms` table (ADR 0082). Collections report `classification` and `can_reorder`; terms are ordered on the ordering screen; the term picker is the reference field, indented for a tree (`admin/src/admin/entry/Reference.tsx`); a classification has its own sidebar group, a kind and term count in the list of collections, and its entries screen reads as terms (a tree, parents, usage, "New term" and a form that adds one: `admin/src/admin/lists/terms.ts`, `term-rows.ts`, `TermAdd.tsx`, `e2e/admin-classifications.spec.ts`); the entries list filters by term (`TermFilter.tsx`, the ADR 0011 filter, tested in `core/api/terms_test.go`); a term page lists the entries tagged with it or with a term below it (`core/render/terms.go`, the demo theme, goldens "term page …") | The term page reuses the `entry` template (no `term/<handle>` template), lists 50 entries at most with no pagination, and looks at top-level reference fields only. Terms cannot yet be created from the picker |
| F-CONT-07 | Done | Global content and menus as collections of a `kind`: `core/content/single.go`, `core/api/menus.go`, `admin/src/admin/site/`, `e2e/admin-site.spec.ts`, ADR 0055 | Menus are only read through `GET /api/v1/menus/{menu}`; writes go through entries |
| F-CONT-08 | Partial | References, polymorphic `To`, "used in", confirmation before deleting: `core/content/references.go`, `references_test.go`, `admin/src/admin/entry/UsedIn.tsx`, `TrashDialog.tsx` | `include` works in the API, three levels deep (ADR 0078, `include.go`, `include_test.go`); the `include` of a theme's templates is still refused. References live in `data`, not in an `entry_relations` table, so reverse links are a JSONB containment scan |
| F-CONT-09 | Done | Schema revisions, revert, refusal of lossy changes with an explicit migration: `core/content/migration.go`, `schema_test.go`, `e2e/modelling.spec.ts`; migrations reversible, `core/database/migrate_test.go` | Export and import of the schema as files (v1.0 scope) is not started |

## Editing and publishing (F-EDIT)

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-EDIT-01 | Partial | Fluid editor: `/` menu, drag and drop, quote, media (image, gallery, file), buttons, table, details, columns: `admin/src/editor/` (the sidebar has an Entry tab for the fields, search and sharing, languages and templates, and a Block tab: `use-side.ts`, `e2e/admin-entry-tabs.spec.ts`), `e2e/slash-menu.spec.ts`, `core-blocks.spec.ts`, `media-blocks.spec.ts` | No callout block, no embed (provider allowlist and CSP decision pending), no video or audio block |
| F-EDIT-02 | Partial | Page mode through theme blocks, patterns, section and columns, inspector, block styles: `themes/demo`, `core/styles`, `e2e/theme-blocks.spec.ts`, `styles-*.spec.ts`; ADRs 0040 to 0043. **Templates** (article, landing page, FAQ shipped, others saved from an entry) and **locked blocks** enforced in the editor and in Go: `core/templates`, `core/content/blocklocks.go`, `admin/src/editor/locked-blocks.ts`, `admin/src/admin/NewEntryDialog.tsx`, `e2e/templates-locks.spec.ts`; ADR 0080 | A collection cannot start from a template (the model editor has no budget), locks are not read inside repeaters, no per-region editable parts inside a locked block |
| F-EDIT-03 | Done | Five statuses, schedule and unschedule, publish and unpublish, archive, own and all scopes, conflict on a moved revision, alt text warning: `core/content/workflow.go`, `scheduler.go`, `core/publishing`, `e2e/admin-workflow.spec.ts`, ADR 0044 | The scheduler is a polling loop of one instance (see "Production wiring") |
| F-EDIT-04 | Done | Autosave, revisions, side-by-side comparison, restore: `core/content/revisions.go`, `admin/src/admin/autosave.ts`, `Comparison.tsx`, `History.tsx`, `e2e/admin-workflow.spec.ts` | |
| F-EDIT-05 | Done | Soft lock per entry in the database, claimed and refreshed by one call, expiring after 45 s, taken over on purpose, never read by a save: `core/entrylock`, `core/entrylock/postgres` (concurrent claims), `admin/src/admin/entry/EntryTools.tsx`, `e2e/templates-locks.spec.ts`; ADR 0080 | Presence is per entry, not per block; no list of who has what open |
| F-EDIT-06 | Done | Device preview at one width per breakpoint, in a sandboxed iframe, token link: `core/preview`, `core/render/preview.go`, `admin/src/editor/PreviewPanel.tsx`, `e2e/device-preview.spec.ts`, ADR 0041 | The "side-by-side live preview" row of the v1.0 scope (preview next to the editor) is not built |

Editor parity (`Editor-Gutenberg-parity.md`): batches K0 to K11 are merged except what is listed here. K4 (Escape, arrows
between blocks, labelled regions), K5 (heading level, `x-rubrel-titles`, `x-rubrel-group`), K6 (level picker, list type and
indent, table menu, sideways movers), K8 (most used, drag from the inserter, 350 px) and K9 (top toolbar, spotlight,
distraction free, read-only Markdown and JSON views, preferences) are done. Still open: stacked movers, column vertical
alignment, the inserter's rendered `examples`, the caret-in-block preference, editable Markdown and JSON views, and the
*Later* rows (block locking, rename, notes, synced patterns, zoom out, `[[` links, bindings, welcome tour). The editor
chunk alone is 52 kB of 150, but the gate only reads that file: the editor really costs it plus the shared `floating`
chunk (about 146 kB brotli together).

Block styles (`Block-styles.md`): milestones 1 to 11 are merged (supports, `styles.json`, responsive values, colour,
typography, border, shadow, block styles, anchor and classes, custom values with `styles.manage`, copy and paste
styles, Go resolver). Evidence: `core/styles` (fuzz tests included), `core/render/styles.go`, `e2e/styles-*.spec.ts`.
Open: styling several selected blocks at once (decision 7, *later*).

Rendering (`Rendering.md`): milestones 1 to 14 are merged: theme kit, canvas theme blocks, inline regions, pattern
previews, `core/render`, Markdown in Go, React engine under a supervisor, degraded mode with stale pages, render
budgets (`core/render/react/budget_test.go`), device preview, cross-rendering goldens
(`core/render/golden/golden_test.go`), templ engine and demo theme in templ (`themes/demo/templ`). Headless is selected
by manifest (`cmd/rubrel/site.go`). Open: the four "still open" questions of section 9 (templ blocks in the editor,
theme packaging, the Inertia label, harness changes), all owner decisions.

## Media (F-MED)

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-MED-01 | Done | tusd resumable upload to 2 GB, sniffed types, decoding before acceptance, drag and drop, local directory or S3-compatible bucket: `core/media/tus`, `core/media/policy.go`, `core/media/s3store`, `admin/src/admin/media/upload.ts`, `e2e/media.spec.ts`, ADRs 0049, 0054, 0083 | |
| F-MED-02 | Done | Several libraries with a blueprint of content-model fields compiled to JSON Schema, chosen at upload or by moving a file, edited with the field editor: `core/media/library.go`, migration 0022, `/api/v1/asset-libraries`, `admin/src/admin/media/Libraries.tsx`, `e2e/media-libraries.spec.ts`, ADR 0090 | Permissions are not per library; a blueprint takes single plain values only |
| F-MED-03 | Partial | Focal point, named crops, usage, signed imgproxy URLs with WebP/AVIF: `core/media/imgproxy`, `core/media/public`, `admin/src/admin/media/AssetDetail.tsx`, `e2e/media.spec.ts` | Variants are never verified against a running imgproxy in CI (tests use a fake); imgproxy is optional and unset by default |
| F-MED-04 | Not started | `Asset.provenance` column only | Any AI analysis (needs the AI layer) |
| F-MED-05 | Partial | Search, filters, smart collections (saved searches), identical files by `sha256` and resized or re-encoded copies by difference hash: `core/media` (`library.go`, `perceptual.go`), `admin/src/admin/media/MediaHome.tsx`, `e2e/media-libraries.spec.ts`, ADRs 0078, 0090 | No natural-language search (needs the AI layer); files uploaded before migration 0022 have no hash |
| F-MED-06 | Done | Credit, licence, expiry date, usage list, "expiring" filter; hourly alert per file and date (audit line, `media.rights_expiring` webhook) and a warning on the media screen: `core/media/expiry.go`, `AssetDetail.tsx`, `MediaHome.tsx`, ADR 0090 | No email (no mail layer yet) |

## Search and related entries (F-RECH)

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-RECH-01 | Partial | Palette with screens, forms, entry titles, media, per-permission, global keys, screen help, and the capabilities of the open entry: `admin/src/admin/shell/Palette.tsx`, `commands.ts`, `entryCommands.ts`, `e2e/palette.spec.ts`, `e2e/palette-run.spec.ts`, ADR 0056 | Content search is one request per collection, titles only. Built without cmdk (licence allowlist). The palette runs the registry's capabilities on the open entry (`core/api/palette.go`, ADR 0056); commands that need other input than the entry (a date to schedule) are not offered |
| F-RECH-02 | Not started | No `tsvector`, no pgvector, no search route or page (`grep` finds none outside ADR 0027) | All of it; it is an MVP row ("search on the site") |
| F-RECH-03 | Partial | Pins, exclusions and ranking by shared terms, per collection (ADR 0093): `core/content/related.go`, `related_test.go`, `GET .../entries/{id}/related`; `related` in the page's view, both demo templates and the Markdown: `core/render/related.go`, `related_test.go`; pinning, order and hiding in the Entry tab: `admin/src/admin/entry/RelatedPanel.tsx`, `e2e/admin-related.spec.ts` | Similarity: `content.RelatedRanker` is its place, embeddings are lane O |

## AI (F-IA)

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-IA-01 | Not started | | `TaskRunner`, profiles, provider keys |
| F-IA-02 | Partial | MCP writes are drafts only, publish and delete are refused to tokens and agents: `core/entrycapability/write.go`, `core/publishing`, `core/mcpserver`, `cmd/rubrel/mcp_test.go`; revisions comparison tool | No suggestion record and no approve-a-diff flow (no AI producer exists yet) |
| F-IA-03 | Partial | MCP at `/mcp`, stateless, token permissions, field rules, rate limits, audit: `core/mcpserver`, `docs/MCP.md`, `cmd/rubrel/mcp_test.go` | Entries and schema only: **no media tools, no classification tools**, no resources or prompts. OAuth-only clients cannot connect |
| F-IA-04 | Partial | Every MCP call is audited (token, tool, entry, field names): `core/audit`, `docs/MCP.md`; revisions carry `author_kind` `agent` | No budget, no `ai_jobs`, no "AI-generated" mark per entry |
| F-IA-05 | Not started | The MCP doc warns that enabling it exposes content to the client's provider | No provider configuration or consent exists to enforce |
| F-IA-06 | Partial | Registry with typed JSON Schema, permission, surfaces: `core/capability`, content and publishing capabilities in `core/entrycapability` and `core/publishing`; MCP generated from it | The API, MCP, Agents and Palette surfaces are served (the palette through `/api/v1/palette/*`). WebMCP is declared but nothing reads it, no module can register capabilities |
| F-IA-07 | Not started | | Site skills (storage, admin, MCP resources) |
| F-IA-08 | Partial | `AGENTS.md` and `CLAUDE.md` for this repository; six developer skills in `.agents/skills/` (collection, block, theme, module, harness, WordPress migration) and a project template with its own `AGENTS.md` (`templates/project/`), checked by `templates/project/project_test.go` | The module skill says that `core/extension` does not exist yet and must be revised when it does (the WordPress skill was, with the importer, ADR 0084); no skill for a field type, an AI task or an ADR |
| F-IA-09 | Not started | Asset `provenance` column and `author_kind` only | Per-block marks, notice, C2PA handling, tests of the Harness gate |

## Site agents (F-AGENT)

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-AGENT-01 | Not started | | Agent templates, profile, budget |
| F-AGENT-02 | Partial | Agent accounts hold agent roles only, never sign in, cannot publish or delete: `core/auth/accounts`, ADRs 0016, 0052, `e2e/admin-access.spec.ts` | The "agent" itself (skills, capability list, model profile) |
| F-AGENT-03 to 06 | Not started | | Triggers, "To rework" queue, `agent_runs`, templates. Needs the AI layer and a job queue |

## Contextual help (F-AIDE)

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-AIDE-01 | Done | Keys per screen, collection, field and action served by `core/help` (`GET /admin/help`), hints and tooltips in the entry form, panel (`admin/src/admin/shell/Help.tsx`), first-article tour without a library (`admin/src/admin/help/Tour.tsx`), remembered per person (`help_tours_seen`); `core/help/*_test.go`, `cmd/rubrel/help_test.go`, `e2e/admin-help.spec.ts`, ADR 0079 | Tours for other journeys; translations (the catalog is one file per locale) |
| F-AIDE-02 | Done | Modules declare through `help.Registry.Declare`; site overrides per key and locale (`help_entries`, permission `help.manage`, audited), "Help texts" screen | Lane F's registry still has to call `Declare` for its modules |
| F-AIDE-03 | Not started | | Needs the AI layer and F-AIDE-02 |

## Users and security (F-USR)

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-USR-01 | Done | Roles, permissions per collection, field and action, default grants, no escalation: `core/permission`, `core/content/grants.go`, `fieldrules.go`, `admin/src/admin/access/`, `e2e/admin-access.spec.ts`, ADRs 0013, 0052, 0053 | |
| F-USR-02 | Partial | Passkeys, recovery codes, personal tokens, sign-in codes by invitation, re-authentication within 10 minutes: `core/auth/passkeys`, `core/auth/session.go`, `Reauth.tsx`, ADR 0052 | **No password and no TOTP** (the specs say "password + 2FA"; the build uses tokens and passkeys instead, an owner decision to confirm), **no OIDC SSO**. Rate limit and lockout are in memory (`core/auth/ratelimit.go`) |
| F-USR-03 | Done | Append-only log of sign-ins, schema, publishing, MCP calls and refusals, viewer with filters: `core/audit`, `core/auth/postgres`, `AuditScreen.tsx`, `e2e/admin-access.spec.ts` | AI actions are logged only as far as MCP exists |

## Multilingual, SEO, extensions, import

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-I18N-01 | Partial | Locales per site, translation groups, fields shared by all languages, `/<locale>` URLs, hreflang and sitemap alternates, draft copies to translate, language switch in the entry, menu and global screens: `core/content/translations.go`, `core/render/languages.go`, `core/api/translations.go`, `admin/src/admin/languages/`, `cmd/rubrel/multilingual_test.go`, `admin/e2e/admin-languages.spec.ts`, ADR 0091 | The admin is English only. No assisted translation, no "out of date" mark on a translation, no language filter in the entry list (the list, the home and the palette name the language of a version), no language switcher in the themes |
| F-SEO-01 | Done | Title, description, canonical, noindex, Open Graph, JSON-LD, sitemap, robots, `llms.txt`, redirects with history: `core/seo`, `core/render/head.go`, `admin/src/admin/site-settings`, `SeoPanel.tsx`, `e2e/admin-seo.spec.ts`, `cmd/rubrel/seo_test.go`, ADR 0051 | |
| F-SEO-02 | Done | `Accept: text/markdown` with `Vary`, rendered from the block tree, Content-Signal lines configurable: `core/render/accept.go`, `core/render/markdown`, `core/seo/public.go`, `cmd/rubrel/site_test.go` | |
| F-SEO-03 | Done | Web Bot Auth (RFC 9421, Ed25519) verified against key directories fetched through `core/outbound`, verified / claimed / human classes, policy per agent (allow, limit, block) on the public site and in `robots.txt`, privacy-minimal counts with retention, a lazy "Agent traffic" screen: `core/botauth`, `core/botauth/postgres`, `cmd/rubrel/botauth_test.go`, `admin/src/admin/agents`, `admin/e2e/admin-agents.spec.ts`, ADR 0085 | RSA-PSS, `jwks_uri` and `cimd` discovery, signed directories, nonces and limits shared between instances |
| F-EXT-01 to 03 | Not started | The capability registry is the only extension-shaped code | Module registration, manifest, events, filters, interceptors, the catalog, capability acceptance. `core/` is not yet written as modules |
| F-IMP-01, 02 | Done | WXR and REST readers, Gutenberg and classic HTML to blocks with flagged placeholders, ACF fields, taxonomies, media through `core/outbound` and the media service, redirects, drafts only, idempotent runs, dry run and report, permission `imports.manage`: `core/wpimport`, `core/wpimport/postgres`, `cmd/rubrel/import.go`, `admin/src/admin/wpimport/ImportScreen.tsx`, `admin/e2e/admin-import.spec.ts`, migration 0020, ADR 0084 | WordPress authors are kept as text (no account is made); PHP-serialized ACF values are listed for hand rework; the REST reader reads public data only; no redirects for terms or files |

## Technical specification (`Technical.md`)

| Topic | Status | Evidence and gap |
| --- | --- | --- |
| Laravel Go foundation (ADR 0001, 0059) | Partial | v0.3.0, behind `core/foundation`: application, configuration, routing, security headers, the lifecycle of `rubrel serve` and the scheduler. Sessions, cache, migrations, queues and the HTTP server itself are not on the framework yet; the plan by lanes is in `docs/LARAVEL-GO.md` |
| Service layer for every surface, one query grammar, Problem Details | Done | `core/content`, `core/problem`, `core/api`, ADR 0011. Grammar gap: `include` |
| REST, OpenAPI 3.1, `v1` | Done | `api/openapi.json` generated and checked by `make generate-check` |
| Signed webhooks, TypeScript SDK, MCP client | Not started | MVP scope row "REST + OpenAPI, webhooks" is half met |
| JSONB entries, revisions, audit, tokens, assets, redirects | Done | migrations 0001 to 0009 |
| `entry_relations`, `embeddings`, `ai_jobs`, `help_entries`, `extensions`, `agents`, `agent_runs` tables | Not started | None exists |
| Full-page cache in Valkey | Partial | In-memory page cache with stale and hard TTL (`core/render/pagecache`); Valkey is named in the code as "later". ADR 0018 is not implemented |
| Rate limiting per token and IP | Partial | In memory, one instance (`core/auth/ratelimit.go`, `core/mcpserver/limit.go`) |
| Security headers, CSP with nonces, SSRF, Argon2id | Partial | Headers and nonces done (`core/server/server.go`, `core/render/site.go`); no outgoing-request guard exists (no outgoing request yet); no password hashing (no passwords) |
| Files: sniffed, decoded, never executed, SVG | Partial | `core/media`, ADR 0054; SVG is refused outright (`core/media/policy.go`), not sanitised |
| Observability (OpenTelemetry), `/health`, `/ready` | Partial | `/ready` with named checks (`core/server/server.go`); no OpenTelemetry, structured logs through `slog` only |
| Single binary, immutable production, supply chain (SBOM, signing) | Partial | `make build` gives one binary of 29 MB (`docs/MEASUREMENTS.md`); no Dockerfile, no release workflow, no SBOM, no signing |
| `SECURITY.md`, CLA, code of conduct | Not started | None in the repository |

## Non-functional requirements

Measured on 14 December (`docs/MEASUREMENTS.md`, one machine, loopback): cached page p95 under 0.3 ms, uncached 1 to
21 ms, API 50 entries 24 to 29 ms at 10 clients, binary 29 MB, idle memory 26 MB. With Laravel Go (16 December) the
`make build` binary is 83 MB and resident memory 7 to 10 MB higher. **Missed: idle memory after load,
157 to 159 MB (232 MB with a full page cache)**; the proposed fix (a default memory limit or a smaller cache) is
undecided. Not measured: Core Web Vitals, admin timings, 100,000 entries and 50,000 media items, several instances. The admin
is tested in Chromium only (no Firefox, Safari, Edge). Not started: availability, backups and restore drill,
GDPR export and deletion of personal data, RGAA audit, ASVS review, upgrade tests. The reference theme's accessibility is
covered by axe on the admin screens (`e2e/a11y.spec.ts`), not on the public theme.

## Harness (`Harness.md`) and milestones

Present: gofmt, `go vet`, golangci-lint with gocognit and depguard, ESLint, Prettier, jscpd, dupl, race tests with the
coverage ratchet (`harness/coverage.txt`, baseline 97.0), integration tests on pgvector (skipped locally without the
URL, failing in CI), migrations up and down (`core/database/migrate_test.go`), native fuzz tests (`core/styles`,
`core/richtext`, `core/content`, `core/render/markdown`, `core/validation`), render budgets, editor input latency, size
budgets, axe, gitleaks, osv-scanner, Semgrep, govulncheck, licence checks, generated code checks, actionlint, PR spec
reference.

Missing: Schemathesis, oasdiff, benchstat regression gate, the generated authorization matrix (route and tool by role),
Firefox and WebKit runs, visual regression, Lighthouse CI, k6 on 100,000 entries, ZAP, Trivy, SBOM and signing,
Gremlins, all **Nightly** jobs (there is no scheduled workflow: the fuzz tests run as ordinary tests with their seeds
only), AI evaluations, agent guardrail tests, the requirements traceability report, log-content tests, SLO monitoring.

Milestones of the Vision (an embedded block, so read through its proxies): POC criterion of `GETTING-STARTED.md` step 2
is met in the parts (collection, entry in the editor, API, MCP), without a recorded end-to-end review by the
maintainer; **alpha** (MVP scope with the full harness) is not met, for the gaps above; beta (three pilot sites) and
v1.0 readiness items (audit, RGAA, backup drill, upgrade, pilots, documentation, `SECURITY.md`, CLA, assignment) are
open. `CODEOWNERS` still lists only the harness, migrations, dependencies and ADRs: the code of auth, permissions,
uploads, publishing and MCP now exists and is **not** listed (owner action below).

# Backlog

Order is by the Vision scope table: unfinished MVP rows first, then v1.0, then Later. Sizes: **S** one PR under about
400 lines, **M** two to four PRs, **L** five or more. "Review" marks a sensitive zone of `AGENTS.md` (permissions, auth,
uploads, publishing, MCP, data migrations, AI providers, extension execution) that the owner must review; harness and
ADR changes are protected zones too.

## Shared hot spots (every lane must plan around them)

- **Go coverage 97.0, no headroom.** The ratchet only goes up. Any new Go code ships with tests covering it at 97 percent
  or better, or the lane lowers the total. Never edit `harness/coverage.txt` to fit.
- **Admin size budgets, `admin/.size-limit.json`** (protected; every lane that adds admin code edits it, so rebase
  often and add only your own lines): entry chunk 65 kB, `AdminApp` 6 kB (it already overflowed once, `29614ed`), editor
  chunk 150 kB at about 149.7 (nothing may land in it, only in lazy chunks), `Palette` 2.5 kB, `Tools` 2 kB.
- **Migrations**, numbered from 0010, assigned below so lanes do not collide. `**/migrations/` is in `CODEOWNERS`.
  `CREATE INDEX CONCURRENTLY` cannot run inside the migration transaction: a lane that needs it says how it will run it.
- **ADRs** from 0060, assigned below. New ADRs are *Proposed*; `docs/adr/README.md` (the index) is touched by all, so
  add your row last.
- Generated and wiring files several lanes touch: `api/openapi.json` (regenerate, do not hand-merge),
  `core/server/server.go` `Handler`, `cmd/rubrel/run.go` and `site.go`, `admin/src/admin/AdminApp.tsx` and `router.ts`,
  `admin/src/i18n/en.ts`, `admin/e2e/a11y.spec.ts` (screen list), `core/capability` registry.

## Lane index

| Lane | Priority | Size | Migration | ADR | Review | Depends on |
| --- | --- | --- | --- | --- | --- | --- |
| A Harness gates | MVP | L | none | 0060 | Yes (harness) | none |
| B Site search | MVP | M | 0010 | 0061 | Yes (reads published copies) | none |
| C Webhooks and outgoing guard | MVP | M | 0011 | 0062 | Yes (outgoing requests, permissions) | none |
| D Help API and tours | MVP | M | 0012 | 0063 | No | none |
| E Authentication: password, 2FA, OIDC | MVP | L | 0013 | 0064 | Yes (auth) | owner decision |
| F Compiled modules and extension points | MVP | L | none | 0065 | Yes (extension execution) | none |
| G Content-type templates and locks | MVP | M | none | 0080 | Yes (permissions) | none |
| H Palette runs capabilities | MVP | S | none | amend 0056 | Yes (permissions) | none |
| I Developer skills and project template | MVP | S | none | none | No | none |
| J Content model gaps | MVP | M | 0014 | 0067 | Yes (migration) | none |
| K Soft locking | MVP | S | none | 0080 | No | none (built on the database) |
| L Editor parity K4 to K9 | MVP | L | none | none | No | none |
| M Production wiring | MVP | L | none | 0068 | Yes (rate limit, storage) | none |
| N Laravel Go adoption | MVP | L | none | 0059 | Yes | step 1 done; the rest by layer |
| O AI layer | v1.0 | L | 0015 | 0069 | Yes (providers) | owner decisions |
| P Media v1.0 | v1.0 | M | 0016 | none | Yes (uploads) | O for analysis |
| Q Multilingual | v1.0 | L | 0017 | 0070 | No | O for translation |
| R Skills, agents, AI Act | v1.0 | L | 0018 | 0071 | Yes | O |
| S Web Bot Auth | v1.0 | M | 0019 | 0085 | Yes (auth) | none |
| T WordPress import | v1.0 | L | 0020 | 0073 | Yes (outgoing, uploads) | C (outgoing guard) |
| U Schema files, SDK, MCP Apps | v1.0 | M | none | 0074 | Yes (MCP) | none |
| V Related entries | v1.0 | M | 0021 | none | No | B, O |
| W Owner and docs actions | now | S | none | none | Owner | none |

## MVP lanes

**A. Harness gates (L, three PRs).** Files: `Makefile`, `.github/workflows/`, `harness/`, `tools/`; no product code.
(1) Contract: Schemathesis on `api/openapi.json`, oasdiff against `main`, benchstat. (2) Browsers and looks: Firefox
and WebKit in `admin/playwright.config.ts`, visual regression, axe on the public demo theme, Lighthouse CI. (3) Nightly
workflow: native fuzzing for longer, k6 on 100,000 entries and the 50,000-media dataset, ZAP baseline, simulated
failures, flaky-test rerun, then the generated authorization matrix (every route and MCP tool by every default role,
from `core/capability` and the OpenAPI document) and the requirements traceability report. Trivy, SBOM and cosign wait
for a Dockerfile (lane M). Review: yes, all of it is a protected zone. Does not touch the lanes' files except the
authorization matrix, which reads them.

**B. Site search, F-RECH-02, then the palette's content search (M).** Migration 0010: `search tsvector` on entries,
GIN index, written from the published copy only (ADR 0044). New `core/search` behind a `SearchIndex` interface (ADR
0027), `GET /api/v1/search`, a `/search` page in the rendering path (`core/render`), faceting on collections, typo
tolerance with `pg_trgm`. Vectors and rank fusion are lane V and O. Touches `core/content` (index on publish and
unpublish), `api/openapi.json`, `core/server`. Admin cost: switch `Palette.tsx` to the one search route (net negative).

**C. Webhooks and the outgoing guard, MVP row "REST + webhooks" (M).** Migration 0011: `webhooks` and `webhook_deliveries`.
`core/outbound`: the SSRF guard (host allowlist, internal addresses blocked, DNS rebinding check) as a reusable client,
needed again by import, the MCP client and AI providers. HMAC signature, retries with growing delay, events on create,
update, publish, unpublish, delete. New permission `webhooks.manage` (ADR 0013 grammar), a small admin screen (about
1.5 kB lazy). Review: yes.

**D. Contextual help, F-AIDE-01 and 02 (M).** Migration 0012: `help_entries`. `core/help` with keys per screen,
collection, field, action; module declaration through the registry (lane F); site override screen. Move the
`help.<screen>` strings out of the admin bundle into the served set. Guided tours: driver.js (ADR 0029) in a lazy chunk,
first tour for the persona's first article. Admin: `Help.tsx` (0.6 kB budget) and a new override screen. The help
assistant (F-AIDE-03) waits for lane O.

**E. Authentication, F-USR-02 (L).** Migration 0013. Password with Argon2id (`golang.org/x/crypto` is already
indirect), TOTP with recovery codes reusing `recovery_codes`, OIDC through a vetted MIT library, lockout in the shared
store of lane M. **Owner decision first**: the build deliberately signs in with tokens and passkeys (ADR 0046); do we add
passwords or keep passkey-first and only add OIDC. ADR 0064 records the answer. Review: yes, strictest.

**F. Compiled modules and extension points, F-EXT-01 to 03 (L, four PRs).** `core/extension`: `Register(module)`,
manifest, typed events, filters, interceptors and the service container (ADR 0017), capability acceptance, the generated
catalog (`make generate`) and an "Extension points" screen. Rewrite one core feature as a module to prove the design
rule. Hot spots: `core/server/server.go`, `cmd/rubrel/run.go`, `core/capability`. Land it before lanes D, G, R so they
can declare through it. Review: yes.

**G. Content-type templates and block locks, F-EDIT-02 (M).** A `template` per blueprint in the model (initial
document with locked regions), `NewEntry.tsx` applies it, section locking enforced in the editor and validated in Go.
Lazy chunks only (editor chunk is full). Locks follow permissions: a locked block is editable by roles with
`entries.template` (new action, ADR 0013 grammar). `core/model`, `core/validation`, `core/blocks/schemas`.
*Built (ADR 0080, migration 0013, PR for lane G+K):* templates are shipped files and saved rows rather than a model key, the permission is the site-wide `templates.manage`, and the lock rule is in `core/content/blocklocks.go`. A collection starting from a template is open.

**H. Palette runs capabilities (S).** Route listing and running the `palette` surface (`core/capability/export.go` has
the export), executed with the session's permissions, audited, re-authentication for sensitive ones. Amends ADR 0056.
Admin: `Palette.tsx` budget 2.5 kB. Review: yes.

**I. Developer skills and project template, F-IA-08 (S).** `.agents/skills/` (add a field type, a block, a migration, an
API route with tests, a theme), a project template folder carrying `AGENTS.md`. Documentation only. Owner action: accept
that this repository's own `.agents` doubles as the template.

**J. Content model gaps, F-CONT-01, 05, 06, 08 (M).** *The term screens, the term picker, the entries filter, the
order screen and term pages of F-CONT-01 and 06 are done (ADR 0082); a `terms` table is not needed, terms are entries.* Migration 0014: indexes for `Indexed` fields (generated column
and B-tree, created in the background), so sorting and filtering on them work; `include` of references up to depth 3
(`core/content/query.go`); manual ordering (a `position` for `manual` sort) and tree order; term screens and a
term picker in the entry form; optionally an `entry_relations` table if the JSONB scan is too slow at 100,000 entries.
Review: yes (migration). Conflicts with lane B on `core/content`: sequence B first or coordinate on `query.go`.

**K. Soft locking, F-EDIT-05 (S).** A heartbeat record per entry and user, the warning in `EntryEditor.tsx` through
`entry-session.ts`. With one instance an in-memory record suffices; several instances need lane M.
*Built (ADR 0080):* the record is a database row with the database's own clock, so several instances agree without lane M; the notice is in `entry/EntryTools.tsx`.

**L. Editor parity, K4, K5, K6, K8, K9, then the *Later* rows (L, one PR per batch).** `admin/src/editor/` only, each
batch in a lazy chunk, with the editor chunk kept at or under 150 kB. Also update the parity matrix rows that are stale.
No Gutenberg code, styles, icons or text (ADR 0010). Callout block and embeds (provider allowlist, CSP, ADR needed)
close F-EDIT-01.

**M. Production wiring (L).** Valkey (ADR 0018): shared page cache, rate limits and lockout, the lock and schedule
leases, so that several instances run; S3 or Cellar `Storage`; OpenTelemetry traces and metrics; a Dockerfile and a
release workflow with SBOM and signing; a default memory limit or a smaller cache to meet "idle memory after load"
(`docs/MEASUREMENTS.md`); `/health`. `SECURITY.md`. Hot spots: `cmd/rubrel/run.go`, `core/server`, `core/auth/ratelimit.go`.
Review: yes for rate limits and storage.

**N. Laravel Go adoption (L, started 2026-12-16, on the 0.x releases).** Step 1 is done: the server is a Laravel Go
application (`core/foundation`). The remaining lanes, layer by layer (CLI, observability, events, cache and limits,
database and migrations, queues, mail, authentication), with what the framework lacks and how each gap is bridged, are
in `docs/LARAVEL-GO.md`, section 3 (ADR 0059).

## v1.0 lanes

**O. AI layer (L).** Migration 0015: `ai_jobs`, provider settings (keys encrypted in the database), budgets.
`TaskRunner` with the seven tasks, profiles per task, outputs validated against JSON Schema, consent before any data
leaves (F-IA-05), budget cut-off, per-entry and per-block AI marks (F-IA-04, F-IA-09), evaluation sets in
`harness/evals/` (lane A runs them). Everything later depends on it: media analysis, translation, help assistant, agents.
Review: yes (providers). Owner decisions: provider list, key storage.

**P. Media v1.0 (M).** Migration 0022: media libraries with a metadata blueprint (F-MED-02), near-duplicate
detection and smart collections (F-MED-05), rights alerts (F-MED-06). **Built** (ADR 0090). C2PA manifests survive the
import because originals are kept byte for byte; reading them goes with the AI Act work. AI analysis (F-MED-04) and
natural-language search after O. Review: yes (uploads, migration).

**Q. Multilingual, F-I18N-01 (L).** Migration 0017: locales per site, translation group, shared fields copied on save,
`localizable` in the model (also closes F-CONT-05), locale switcher in the admin, French admin strings (formal "vous"),
hreflang. Assisted translation as a draft after O.

**R. Site skills, agents, AI Act (L).** Migration 0018: `agents`, `agent_runs`, skills as versioned entries (F-IA-07),
MCP resources and prompts, the four agent templates, the "To rework" queue, triggers, run log with replay and undo,
AI Act notice and the transparency tests. After O and F. Review: yes. Multi-step agents, A2A and commerce stay *Later*.

**S. Web Bot Auth, F-SEO-03 (M).** Migration 0019, middleware verifying RFC 9421 signatures, policy per operator, traffic
statistics screen. Review: yes (auth). Independent.

**T. WordPress import, F-IMP-01 and 02 (L).** Migration 0020 for import runs. WXR and REST readers, ACF fields, taxonomies,
media through the upload pipeline, redirects, shortcodes reported not converted, the report; fuzz target on the
parser. Needs the outgoing guard of lane C. Review: yes. **Built** (ADR 0084): see F-IMP-01, 02.

**U. Schema files, SDK, MCP Apps (M).** Schema export and import as files for Git (ADR 0003), TypeScript SDK generated
from OpenAPI, media and classification MCP tools (F-IA-03), MCP Apps for approving a draft, WebMCP tools declared by the
theme, an MCP client for the admin. Review: yes (MCP).

**V. Related entries, F-RECH-03 (M).** Pins, exclusions and shared terms are built and need no migration (ADR 0093).
Left, after O: a `content.RelatedRanker` on embeddings (`halfvec`, HNSW).

Also v1.0, not laned: the side-by-side live preview, the second rendering engine in other themes, usage-rights alerts
(in P), the French documentation. *Later*: multisite, premium workflow, WASM plugins and registry, agentic commerce,
GraphQL.

## W. Owner and documentation actions (now)

1. Add auth, permissions, uploads, publishing and MCP paths to `.github/CODEOWNERS` (`core/auth/`, `core/permission/`,
   `core/media/`, `core/publishing/`, `core/mcpserver/`, `core/entrycapability/`). Protected file: the owner or an
   explicit approval.
2. Review and accept ADRs 0038 to 0056; all are *Proposed* and the code already rests on them.
3. Decide: the sign-in model (lane E), the memory target (lane M), the open Rendering questions, whether cmdk and its
   0BSD dependency join the licence allowlist (ADR 0056), and the logo.
4. A docs PR to refresh `GETTING-STARTED.md`, the parity "Editor chrome" table and the `Rendering.md` preview note
   with the facts above.
5. Branch protection is unavailable on the private Free plan (`GETTING-STARTED.md`): a red gate does not block a merge.

## Suggested order

Parallel now (no shared files except the hot spots): **A, B, C, D, I, L, W**. Then **F**, **H**, **J**, **G**, **K**,
**M**, **E** after the owner decision. **N** continues layer by layer (`docs/LARAVEL-GO.md`). v1.0: **O** first, then
**P, Q, R, V** in parallel, with **S, T, U** at any time after their dependencies.

# Roadmap status

State of `main` at commit `17fe1f2` (checked on 27 December 2026) against `docs/specs/`. Every status was compared
with the code and the tests of that commit, not with PR descriptions. The tests were read, not run again: the CI run of
that commit is green. A comment, an ADR or a spec table that says "done" was not taken as evidence; where a spec or doc
is wrong today, this file says so.

- **Done**: the requirement works end to end and has a test. Limits that matter are listed in the last column.
- **Partial**: a real part exists; the last column says what is missing.
- **Not started**: no code. A mention in an ADR or a comment is not code.
- Evidence is a code path plus a test. `e2e/` is `admin/e2e/`. 36 ADRs are still *Proposed* (0038 to 0056, 0058, 0075
  to 0080, 0082 to 0091): the owner has not accepted them, so everything below that rests on them rests on proposed
  decisions.

## Summary

| Area | Done | Partial | Not started |
| --- | --- | --- | --- |
| Content (F-CONT, 9) | 9 | 0 | 0 |
| Editing (F-EDIT, 6) | 4 | 2 | 0 |
| Media (F-MED, 6) | 3 | 3 | 0 |
| Search (F-RECH, 3) | 0 | 3 | 0 |
| AI (F-IA, 9) | 0 | 8 | 1 |
| Agents (F-AGENT, 6) | 0 | 1 | 5 |
| Help (F-AIDE, 3) | 2 | 0 | 1 |
| Users (F-USR, 3) | 3 | 0 | 0 |
| I18N, SEO (F-I18N 1, F-SEO 3) | 3 | 1 | 0 |
| Extensions, import (F-EXT 3, F-IMP 2) | 4 | 1 | 0 |
| **All (54)** | **28** | **19** | **7** |

The **MVP content path is built**: model, entries, workflow, revisions, block editor, templates and locks, media, site
search, SEO and agent reading, roles, passkeys, audit log, webhooks, contextual help, MCP drafts, menus and global
content, palette. Several v1.0 rows are built too: multilingual content, media libraries, Web Bot Auth, WordPress
import, the templ engine. What the MVP scope table still lacks: compiled Go modules are built, but cannot give
collections, blocks, routes or screens yet (lane F). The largest block of v1.0 left is everything that needs the **AI layer** (lanes O, R, V).

## Content model (F-CONT)

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-CONT-01 | Done | Collections with name, handle, URL pattern, icon, sort: `core/content/service.go`, `core/api/collections.go`, `admin/src/admin/NewCollection.tsx`, `e2e/modelling.spec.ts`, `core/content/postgres/modelgaps_test.go`. `manual` and `tree` order: `core/content/order.go`, `POST /collections/{collection}/reorder`, the ordering screen `admin/src/admin/lists/Order.tsx` (buttons and Alt+arrows), `admin/e2e/admin-terms.spec.ts`, ADR 0078 and 0082 | Changing a parent from the ordering screen edits the working copy: it reaches the site when the entry is published. At most 1,000 entries are ordered from the screen. Agents never place entries |
| F-CONT-02 | Done | Blueprints: `core/model/model.go`, `core/content/schema_test.go`; the editor chooses one in `admin/src/admin/NewEntry.tsx` | |
| F-CONT-03 | Done | Field sets, edits flow to every blueprint: `core/content/fieldsets.go`, `fieldsets_test.go`, `e2e/modelling.spec.ts` | |
| F-CONT-04 | Done | All 16 types in `core/model/model.go`, one control each in `admin/src/admin/entry/FieldList.tsx`; schema derivation tested in `core/model/model_test.go` | Block-document fields reach the editor only through the rich/blocks field, tested by `e2e/editor.spec.ts` |
| F-CONT-05 | Done | Required, default, validation, help, conditional display (`Field.When`), per-role visibility (`core/content/fieldrules.go`, `fieldrules_test.go`); **indexed** fields get two B-tree expression indexes built in the background (`core/content/postgres/indexes.go`) and can then be sorted on; shared by all languages (`core/content/translations.go`, `translations_test.go`); `core/content/postgres/modelgaps_test.go`, ADRs 0078, 0091 | A field that is not marked indexed is refused as a sort key, on purpose. A media library blueprint offers neither setting |
| F-CONT-06 | Done | A classification is a collection with `Classification` set (flat, or a tree through `parent`): `core/content/grants.go`. Terms are entries, so no `terms` table (ADR 0082). Collections report `classification` and `can_reorder`; terms are ordered on the ordering screen; the term picker is the reference field, indented for a tree, and adds a missing term as a draft (`admin/src/admin/entry/Reference.tsx`, `NewTerm.tsx`, `e2e/admin-terms.spec.ts`); a classification has its own sidebar group, a kind and term count in the list of collections, and its entries screen reads as terms (a tree, parents, usage, "New term" and a form that adds one: `admin/src/admin/lists/terms.ts`, `term-rows.ts`, `TermAdd.tsx`, `e2e/admin-classifications.spec.ts`); the entries list filters by term (`TermFilter.tsx`, the ADR 0011 filter, tested in `core/api/terms_test.go`); a term page has its own template (`term`, `term/<handle>`, else the entry's) and lists, 50 a page, the entries tagged with it or with a term below it (`core/render/terms.go`, the demo theme, goldens "term page …") | A term page looks at top-level reference fields only, and stops at 1,000 entries when they come from several collections |
| F-CONT-07 | Done | Global content and menus as collections of a `kind`: `core/content/single.go`, `core/api/menus.go`, `admin/src/admin/site/`, `e2e/admin-site.spec.ts`, ADR 0055 | Menus are only read through `GET /api/v1/menus/{menu}`; writes go through entries |
| F-CONT-08 | Done | References, polymorphic `To`, "used in", confirmation before deleting: `core/content/references.go`, `references_test.go`, `admin/src/admin/entry/UsedIn.tsx`, `TrashDialog.tsx`. `include` of related entries, three levels deep, filtered by the caller's permissions: `core/content/include.go`, `include_test.go`, ADR 0078 | `include` follows top-level reference fields only. References live in `data`, not in an `entry_relations` table: reverse links are a JSONB containment query (`core/content/postgres/references.go`) |
| F-CONT-09 | Done | Schema revisions, revert, refusal of lossy changes with an explicit migration: `core/content/migration.go`, `schema_test.go`, `e2e/modelling.spec.ts`; migrations reversible, `core/database/migrate_test.go`. Export and import as files for Git, with a dry run: `core/content/schemafiles.go`, `schemaimport.go`, `schemafiles_test.go`, `/api/v1/schema/files`, ADR 0094 | No command and no admin screen for the files; an import deletes nothing |

## Editing and publishing (F-EDIT)

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-EDIT-01 | Partial | Fluid editor: `/` menu, drag and drop, quote, media (image, gallery, file, video, audio, embed), buttons, table, details, callout, columns: `admin/src/editor/` (the sidebar has an Entry tab for the fields, search and sharing, languages and templates, and a Block tab: `use-side.ts`, `e2e/admin-entry-tabs.spec.ts`), `e2e/slash-menu.spec.ts`, `core-blocks.spec.ts`, `media-blocks.spec.ts`; ADR 0102 | Embeds are videos of YouTube and Vimeo only (`core/embeds`, `core/render/embeds.go`, `e2e/embed-player.spec.ts`, `admin-embeds.spec.ts`) |
| F-EDIT-02 | Partial | Page mode through theme blocks, patterns, section and columns, inspector, block styles: `themes/demo`, `core/styles`, `e2e/theme-blocks.spec.ts`, `styles-*.spec.ts`; ADRs 0040 to 0043. **Templates** (article, landing page, FAQ shipped, others saved from an entry; a collection may start its new entries from one) and **locked blocks** enforced in the editor and in Go: `core/templates`, `core/content/blocklocks.go`, `admin/src/editor/locked-blocks.ts`, `admin/src/admin/NewEntryDialog.tsx`, `e2e/templates-locks.spec.ts`; ADR 0080 | A new collection cannot start from a template of fields, locks are not read inside repeaters, no per-region editable parts inside a locked block |
| F-EDIT-03 | Done | Five statuses, schedule and unschedule, publish and unpublish, archive, own and all scopes, conflict on a moved revision, alt text warning: `core/content/workflow.go`, `workflow_test.go`, `scheduler.go`, `core/publishing`, `e2e/admin-workflow.spec.ts`, ADR 0044 | The scheduler polls every 10 s in each instance, as a Laravel Go tick (`cmd/rubrel/run.go`). Email notices do not exist (no mail layer) |
| F-EDIT-04 | Done | Autosave, revisions, side-by-side comparison, restore: `core/content/revisions.go`, `admin/src/admin/autosave.ts`, `Comparison.tsx`, `History.tsx`, `e2e/admin-workflow.spec.ts` | |
| F-EDIT-05 | Done | Soft lock per entry in the database, claimed and refreshed by one call, expiring after 45 s, taken over on purpose, never read by a save: `core/entrylock`, `core/entrylock/postgres` (concurrent claims), `admin/src/admin/entry/EntryTools.tsx`, `e2e/templates-locks.spec.ts`; ADR 0080 | Presence is per entry, not per block; no list of who has what open |
| F-EDIT-06 | Done | Device preview at one width per breakpoint, in a sandboxed iframe, token link: `core/preview`, `core/render/preview.go`, `admin/src/editor/PreviewPanel.tsx`, `e2e/device-preview.spec.ts`, ADR 0041. Side by side with the text from 1024 px: it follows the text, the title and the fields, the page shown stays until the next one has loaded, and the scroll position is kept (`core/render/preview.js`) | |

Editor parity (`Editor-Gutenberg-parity.md`): batches K0 to K11 are merged except what is listed here. Still open:
stacked movers, column vertical alignment, the inserter's rendered `examples`, the caret-in-block preference, editable
Markdown and JSON views, and the *Later* rows (rename, notes, synced patterns, zoom out, `[[` links, bindings, welcome
guide).

Block styles (`Block-styles.md`): milestones 1 to 11 are merged. Evidence: `core/styles` (fuzz tests included),
`core/render/styles.go`, `e2e/styles-*.spec.ts`. Open: styling several selected blocks at once (decision 7, *later*).

Rendering (`Rendering.md`): milestones 1 to 14 are merged: theme kit, canvas theme blocks, inline regions, pattern
previews, `core/render`, Markdown in Go, React engine under a supervisor, degraded mode with stale pages, render
budgets (`core/render/react/budget_test.go`), device preview, cross-rendering goldens
(`core/render/golden/golden_test.go`), templ engine and demo theme in templ (`themes/demo/templ`). Headless is selected
by manifest (`cmd/rubrel/site.go`). Open: the "still open" questions of section 9, all owner decisions.

## Media (F-MED)

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-MED-01 | Done | tusd resumable upload to 2 GB, sniffed types, decoding before acceptance, drag and drop, local directory or S3-compatible bucket: `core/media/tus`, `core/media/policy.go`, `core/media/s3store`, `admin/src/admin/media/upload.ts`, `e2e/media.spec.ts`, `cmd/rubrel/media_s3_test.go` (MinIO in CI), ADRs 0049, 0054, 0083 | |
| F-MED-02 | Done | Several libraries with a blueprint of content-model fields compiled to JSON Schema, chosen at upload or by moving a file, edited with the field editor: `core/media/library.go`, migration 0022, `/api/v1/asset-libraries`, `admin/src/admin/media/Libraries.tsx`, `core/media/library_test.go`, `core/api/media_libraries_test.go`, `e2e/media-libraries.spec.ts`, ADR 0090 | Permissions are not per library; a blueprint takes single plain values only |
| F-MED-03 | Partial | Focal point, named crops, usage, signed imgproxy URLs with WebP/AVIF: `core/media/imgproxy`, `core/media/public`, `admin/src/admin/media/AssetDetail.tsx`, `e2e/media.spec.ts` | Variants are never verified against a running imgproxy in CI (tests use a fake); imgproxy is optional and unset by default |
| F-MED-04 | Partial | An alternative text suggested by AI on the page of an image, from a copy of 1024 px without its metadata, applied when a person approves (ADR 0099): `core/assist`, `core/media/public`, `e2e/admin-ai-assist.spec.ts` | Tags, text in images, transcripts |
| F-MED-05 | Partial | Search, filters, smart collections (saved searches), identical files by `sha256` and resized or re-encoded copies by difference hash: `core/media` (`library.go`, `perceptual.go`), `admin/src/admin/media/MediaHome.tsx`, `e2e/media-libraries.spec.ts`, ADRs 0078, 0090 | Listing 50 of 50,000 files misses its 100 ms target on some nights (see "Non-functional requirements"). No natural-language search (needs the AI layer); files uploaded before migration 0022 have no hash |
| F-MED-06 | Done | Credit, licence, expiry date, usage list, "expiring" filter; hourly alert per file and date (audit line, `media.rights_expiring` webhook) and a warning on the media screen: `core/media/expiry.go`, `core/media/library_test.go`, `e2e/media-libraries.spec.ts`, `AssetDetail.tsx`, `MediaHome.tsx`, ADR 0090 | No email (no mail layer yet) |

## Search and related entries (F-RECH)

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-RECH-01 | Partial | Palette with screens, forms, entry titles, media, per permission, global keys, screen help, and the capabilities of the open entry: `admin/src/admin/shell/Palette.tsx`, `commands.ts`, `entryCommands.tsx`, `core/api/palette.go`, `palette_test.go`, `e2e/palette.spec.ts`, `e2e/palette-run.spec.ts`, ADR 0056 | Entries are found by title only, with one request per collection (`commands.ts`): the palette does not use the search index of F-RECH-02, which holds published copies only. A command that needs other input than the entry (a date to schedule) is not offered |
| F-RECH-02 | Partial | Keyword search over published copies, close spellings with `pg_trgm`, facets by collection, permissions and hidden fields respected, rate limited: `core/search`, `core/content/postgres/search.go`, migration 0010, `GET /api/v1/search`, the `/search` page (`core/render/search.go`); `core/search/search_test.go`, `core/api/search_test.go`, `cmd/rubrel/search_test.go`, ADR 0076. This meets the MVP row "search on the site" | **Meaning**: `VectorSource` is an interface with no implementation, so the hybrid mode answers as keywords. Facets are collections only, not terms or fields |
| F-RECH-03 | Partial | Pins, exclusions and ranking by shared terms, per collection (ADR 0093): `core/content/related.go`, `related_test.go`, `GET .../entries/{id}/related`; `related` in the page's view, both demo templates and the Markdown: `core/render/related.go`, `related_test.go`; pinning, order and hiding in the Entry tab: `admin/src/admin/entry/RelatedPanel.tsx`, `e2e/admin-related.spec.ts` | Similarity: `content.RelatedRanker` is its place, embeddings are lane O |

## AI (F-IA)

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-IA-01 | Partial | Providers (Anthropic Messages API, OpenAI-compatible including local servers), keys sealed and bound to their destination, connection test; `Runner` with a profile per task, versioned instructions, answers checked against a schema, `ai_jobs`, monthly limits (ADR 0098): `core/ai`, `core/ai/postgres`, `harness/evals`, `cmd/rubrel/ai_test.go`; `admin/src/admin/ai`, `e2e/admin-ai-providers.spec.ts`, `e2e/admin-ai-use.spec.ts` | Classification suggestions, embeddings; texts over 24,000 bytes in one translation; evaluations against a real provider are run by hand |
| F-IA-02 | Partial | MCP writes are drafts only, publish and delete are refused to tokens and agents: `core/entrycapability/write.go`, `core/publishing`, `core/mcpserver`, `cmd/rubrel/mcp_test.go`; revisions comparison tool. Suggestions of AI, shown next to what they replace and applied as a draft revision when a person approves: alternative text, summary, title, translation and proofreading (ADR 0099): `core/assist`, `core/ai/postgres`, `cmd/rubrel/ai_test.go`, `e2e/admin-ai-assist.spec.ts` | Agents write drafts, not suggestions |
| F-IA-03 | Partial | MCP at `/mcp`, stateless, token permissions, field rules, rate limits, audit: `core/mcpserver`, `core/entrycapability/catalog.go`, `docs/MCP.md`, `cmd/rubrel/mcp_test.go`. Terms are entries (ADR 0082), so they are read and drafted with the tools of their collection. On a multilingual site, `createTranslation` copies an entry to translate (`core/entrycapability/translate_test.go`). Media library (read-only), the uses of a term, and the classification mark of a collection: `core/entrycapability/media.go`, `terms.go`, `media_test.go`, ADR 0074 | AI does not describe or upload files (a file has no draft); no resources or prompts. OAuth-only clients cannot connect. `docs/MCP.md` does not list `createTranslation` |
| F-IA-04 | Partial | AI tasks: `ai_jobs`, monthly limits per site and task, a line per call without its content (ADR 0098): `core/ai/jobs.go`. Every MCP call is audited (token, tool, entry, field names): `core/audit`, `docs/MCP.md`; revisions carry `author_kind` `agent` or `ai`; the mark of what AI wrote, per entry (ADR 0099): `core/content/ai.go` | Drafts written by agents over MCP carry no mark, only their author |
| F-IA-05 | Partial | AI is off by default; a consent per provider names the classes of data and the address, is recorded, audited and read before each request, and is revoked at once (ADR 0099): `core/ai/service.go`, `service_test.go`, `core/ai/postgres`. The MCP doc warns that enabling it exposes content to the client's provider | The tasks that send content, which go through `ai.Service.Connect` |
| F-IA-06 | Partial | Registry with typed JSON Schema, permission, surfaces: `core/capability`, content and publishing capabilities in `core/entrycapability` and `core/publishing`; MCP generated from it | The MCP surface and the palette (`/api/v1/palette/*`) read the registry; the Agents surface is declared, and no agent exists to read it. A module can add an action (`core/extension/action.go`, ADR 0100). WebMCP is declared but nothing reads it |
| F-IA-07 | Not started | | Site skills (storage, admin, MCP resources) |
| F-IA-08 | Partial | `AGENTS.md` and `CLAUDE.md` for this repository; six developer skills in `.agents/skills/` (collection, block, theme, module, harness, WordPress migration) and a project template with its own `AGENTS.md` (`templates/project/`), checked by `templates/project/project_test.go` | No skill for a field type, an AI task or an ADR |
| F-IA-09 | Partial | Marks in the entry data (`_ai`), kept with each revision, told on public pages (`meta`, JSON-LD, Markdown) unless the site turns it off (ADR 0099): `core/content/ai.go`, `core/render/view.go`, `core/render/public_test.go` | Marks on the HTML of blocks (no task writes blocks yet), visible notice, C2PA handling, tests of the Harness gate |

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
| F-AIDE-02 | Done | Modules declare through `help.Registry.Declare`; site overrides per key and locale (`help_entries`, permission `help.manage`, audited), "Help texts" screen: `core/help/registry_test.go`, `service_test.go`, `e2e/admin-help.spec.ts` | A module declares its help through its manifest (ADR 0100) |
| F-AIDE-03 | Not started | | Needs the AI layer |

## Users and security (F-USR)

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-USR-01 | Done | Roles, permissions per collection, field and action, default grants, no escalation: `core/permission`, `core/content/grants.go`, `fieldrules.go`, `admin/src/admin/access/`, `e2e/admin-access.spec.ts`, ADRs 0013, 0052, 0053 | |
| F-USR-02 | Done | Passkeys, authenticator apps (TOTP) as the second factor of the other sign-ins, required per role, passwords (Argon2id) where the site turns them on, single sign-on (OpenID Connect) where the operator names a provider, recovery codes, personal tokens, sign-in codes by invitation, re-authentication within 10 minutes: `core/auth/passkeys`, `core/auth/totp`, `core/auth/passwords`, `core/auth/sso`, `core/auth/secondfactor.go`, `admin/src/admin/factor/`, `admin/src/admin/password/`, `admin/src/admin/sso/`, `core/auth/totp/totp_test.go`, `core/auth/passwords/passwords_test.go`, `core/auth/sso/sso_test.go`, `e2e/admin-second-factor.spec.ts`, `e2e/admin-passwords.spec.ts`, `e2e/admin-sso.spec.ts`, ADRs 0052, 0096, 0097 | One provider, no SAML. Rate limit and lockout are shared through Valkey when it is configured, else kept per instance (`core/ratelimit`, ADR 0083) |
| F-USR-03 | Done | Append-only log of sign-ins, schema, publishing, MCP calls and refusals, viewer with filters: `core/audit`, `core/auth/postgres`, `AuditScreen.tsx`, `e2e/admin-access.spec.ts` | AI actions are logged only as far as MCP exists |

## Multilingual, SEO, extensions, import

| ID | Status | Evidence | Missing |
| --- | --- | --- | --- |
| F-I18N-01 | Partial | Locales per site, translation groups, fields shared by all languages, `/<locale>` URLs, hreflang and sitemap alternates, draft copies to translate, language switch in the entry, menu and global screens: `core/content/translations.go`, `core/render/languages.go`, `core/api/translations.go`, `admin/src/admin/languages/`, `cmd/rubrel/multilingual_test.go`, `admin/e2e/admin-languages.spec.ts`, ADR 0091. The admin in French, by the choice of a person or their browser: `admin/src/i18n/`, `core/help/catalog/fr.json`, `admin/e2e/admin-french.spec.ts`, ADR 0103. Translations whose source got new text after them are marked in the list and in the entry, and the list narrows to a language: `0028_text_changed.up.sql`, `core/content/translations.go`, `admin/src/admin/lists/LanguageFilter.tsx`, ADR 0103. A page lists the languages it can be read in, shown by both versions of the demo theme: `core/render/languages.go`, ADR 0103 | What the server writes (details of refusals, names of capabilities) is English only. No assisted translation, no way to say that a translation needs no change |
| F-SEO-01 | Done | Title, description, canonical, noindex, Open Graph, JSON-LD, sitemap, robots, `llms.txt`, redirects with history: `core/seo`, `core/render/head.go`, `admin/src/admin/site-settings` (General, Redirects and AI usage screens), `SeoPanel.tsx`, `e2e/admin-seo.spec.ts`, `cmd/rubrel/seo_test.go`, ADR 0051 | |
| F-SEO-02 | Done | `Accept: text/markdown` with `Vary`, rendered from the block tree, Content-Signal lines configurable: `core/render/accept.go`, `core/render/markdown`, `core/seo/public.go`, `cmd/rubrel/site_test.go` | |
| F-SEO-03 | Done | Web Bot Auth (RFC 9421, Ed25519) verified against key directories fetched through `core/outbound`, verified / claimed / human classes, policy per agent (allow, limit, block) on the public site and in `robots.txt`, privacy-minimal counts with retention, a lazy "Agent traffic" screen: `core/botauth`, `core/botauth/postgres`, `cmd/rubrel/botauth_test.go`, `admin/src/admin/agents`, `admin/e2e/admin-agents.spec.ts`, ADR 0085 | RSA-PSS, `jwks_uri` and `cimd` discovery, signed directories, nonces and limits shared between instances |
| F-EXT-01 | Partial | Modules compiled in, listed in `cmd/rubrel/modules.go`, with a manifest compared with what they attach: `core/extension`, `cmd/rubrel/modules_test.go`, ADR 0100. The alert on media rights is a module: `core/modules/mediarights` | A module cannot give collections, fields, blocks, routes, admin screens or migrations. No package to build one's own `main`. The rest of `core/` is not written as modules |
| F-EXT-02 | Done | A module of the site does nothing until an administrator accepts all it does; stored, audited, followed by the other instances: `core/extension/acceptance.go`, `core/content/postgres/extensions.go`, `admin/src/admin/extensions`, `admin/e2e/admin-extensions.spec.ts`, ADR 0100 | It is consent, not a sandbox: only WebAssembly plugins (ADR 0009) would confine a module |
| F-EXT-03 | Done | Filters, interceptors, service replacement and tasks, with time limits and recovery from panics: `core/extension`, `core/extension/points`, ADR 0100. Catalog generated in `docs/EXTENSION-POINTS.md`, "Extension points" screen. Typed events, delivered after the commit on Laravel Go's dispatcher: `core/events`, `core/foundation/events.go`, `core/events/events_test.go`, `cmd/rubrel/events_test.go`, ADR 0088 | Few points so far: two events (`content.changed`, `site.localesChanged`), one filter, one interceptor, one service. A scheduled publication is intercepted when it is scheduled, not when it goes online |
| F-IMP-01, 02 | Done | WXR and REST readers, Gutenberg and classic HTML to blocks with flagged placeholders, ACF fields, taxonomies, media through `core/outbound` and the media service, redirects, drafts only, idempotent runs, dry run and report, permission `imports.manage`: `core/wpimport` (tests and fuzz targets beside the code), `core/wpimport/postgres`, `cmd/rubrel/import.go`, `admin/src/admin/wpimport/ImportScreen.tsx`, `admin/e2e/admin-import.spec.ts`, migration 0020, ADR 0084 | WordPress authors are kept as text (no account is made); PHP-serialized ACF values are listed for hand rework; the REST reader reads public data only; no redirects for terms or files |

## Technical specification (`Technical.md`)

| Topic | Status | Evidence and gap |
| --- | --- | --- |
| Laravel Go foundation (ADR 0001, 0059) | Partial | v0.3.0, behind `core/foundation`: application, configuration, routing, security headers, lifecycle, scheduler ticks, commands, traces and events (`core/foundation/app_test.go`, `commands_test.go`, `events_test.go`). Cache, database and migrations, queues, mail, authentication and the HTTP server are not on it: `docs/LARAVEL-GO.md`, section 3 |
| Service layer for every surface, one query grammar, Problem Details | Done | `core/content`, `core/problem`, `core/api`, ADR 0011; `core/content/query_test.go`, `core/problem/problem_test.go` |
| REST, OpenAPI 3.1, `v1` | Done | `api/openapi.json` is generated, checked by `make generate-check`, and gated by Schemathesis and oasdiff (`make contract-check`). Known findings, not gated: `harness/contract/KNOWN.md` |
| Signed webhooks | Done | HMAC signature, retries, delivery log, secrets sealed in the database, several instances: `core/webhooks`, migration 0011, `cmd/rubrel/webhooks_test.go`, `e2e/admin-webhooks.spec.ts`, ADR 0077 |
| TypeScript SDK | REST client done, not published; `View` types and JSON Schema done | `sdk/typescript`, generated from `api/openapi.json` by `tools/tsclient`, and from the Go view by `tools/viewschema`; gates `make front-sdk` and `generate-check`, ADR 0095, ADR 0104 |
| MCP client | Not started | Lane U |
| Tables: entries, revisions, audit, tokens, assets, redirects, `help_entries` | Done | Migrations 0001 to 0014, 0019, 0020, 0022, 0023, 0026, 0028, each with its `down` (`core/database/migrate_test.go`) |
| Tables: `embeddings`, `ai_jobs`, `extensions`, `agents`, `agent_runs` | Not started | None exists. What is accepted of the modules is a row of `site_settings`, so `extensions` is not needed (ADR 0100). `entry_relations` is not built either, and is still an open question (ADR 0082); a `terms` table is not needed (ADR 0082) |
| Full-page cache | Done | In memory, or shared through Valkey, purged by tag: `core/render/pagecache` (`store_test.go` runs both stores), `cmd/rubrel/shared_test.go`, ADR 0083 |
| Rate limiting per token and IP | Done | One contract for memory and Valkey, counted locally when Valkey is down: `core/ratelimit`, `ratelimit_test.go` |
| Queues | Not started | Webhook deliveries are a PostgreSQL table read by a loop; nothing runs on Laravel Go's queue (lane N) |
| Security headers, CSP with nonces, SSRF, Argon2id | Partial | Headers and nonces (`core/server/server.go`, `core/render/site.go`); every outgoing request goes through one guard, and a test refuses code that does not (`core/outbound/enforce_test.go`). No password hashing, as there are no passwords |
| Files: sniffed, decoded, never executed, SVG | Partial | `core/media`, `core/media/decode_test.go`, ADR 0054; SVG is refused outright (`core/media/policy.go`), not sanitised |
| Observability | Partial | `/health` and `/ready` with named checks, structured logs, OpenTelemetry **traces** to the operator's collector (`core/foundation/tracing.go`, `core/server/tracing_test.go`, ADR 0087), Prometheus **metrics** on an address of their own with example alerts on the SLOs (`core/metrics`, `docs/MONITORING.md`, ADR 0101). No dashboard |
| Single binary, image, supply chain | Partial | `Dockerfile` (two images) and `deploy/docker-compose.yml`; Trivy and an SPDX SBOM on every PR (`make image-check`). Publishing, cosign signature and provenance are in `.github/workflows/release.yml`, which runs on a version tag: **no tag exists, so it has never run** |
| `SECURITY.md`, code of conduct, contributing guide | Done | Texts at the root of the repository; nothing to test |
| CLA | Not started | Announced by the Vision (Governance); no text, no owner decision |

## Non-functional requirements

`docs/MEASUREMENTS.md` (one machine, loopback) and the nightly load gate (`harness/load`, 100,000 entries and 50,000
media items on a GitHub runner) are the sources.

| Requirement | State |
| --- | --- |
| Cached page p95 < 50 ms, uncached < 200 ms, API < 100 ms | Met on the 100,000-entry dataset: 0.4 ms, 4.6 ms and 8.3 ms on 27 December |
| Media list, p95 < 100 ms with 50,000 items | **Unstable**: 73.8 ms on 27 December, but 631, 1,369 and 891 ms on 18, 21 and 22 December, on the same commit. The cause is not known |
| Public front end | Lighthouse CI on the demo theme: score at least 0.9, LCP under 2.5 s, CLS under 0.1, blocking time under 200 ms (`tools/lighthouse/lighthouserc.json`). INP is not measured (blocking time stands for it) |
| Binary < 100 MB | Met on 16 December, not measured since: 83 MB from `make build`, 58 MB with the image's flags |
| Idle memory < 150 MB | Met on Linux: 89 to 90 MB three minutes after API load on a full page cache, 145 to 153 MB right after it (30 December, `docs/MEASUREMENTS.md`, ADR 0101). The 169 to 171 MB of 16 December were read on macOS |
| Admin browsers | Chromium runs every test; Firefox and WebKit run all but the 69 entries of `admin/e2e/browser-gaps.ts`, of which 7 are unexplained and 4 intermittent |
| Accessibility | axe on the admin (`e2e/a11y.spec.ts`) and on the public demo theme (`admin/e2e-public/a11y.spec.ts`). No manual RGAA audit |
| Personal data (GDPR) | Export, erasure to a pseudonym, retention with an hourly purge: API and commands, `docs/PRIVACY.md`, ADR 0101. No admin screen; names inside content are not covered |
| Backup, restore, upgrade | `deploy/backup.sh` and `deploy/restore.sh`; `make restore-drill` and `make upgrade-drill` (up, then back with the `down` scripts) on every pull request, ADR 0101. Buckets rely on their versioning; no drill on the backups of a real site |
| Not started | Admin timings, availability, ASVS review, external audit |

## Harness (`Harness.md`) and milestones

On every pull request, eleven checks: Go (build, race tests, coverage ratchet at 97.0, golangci-lint, govulncheck,
licences) with PostgreSQL, Valkey and MinIO; front end (build, Vitest, ESLint, Prettier, jscpd, licences, size budgets,
axe); security (gitleaks, osv-scanner, Semgrep); contract (Schemathesis, oasdiff, benchstat); public site (axe,
Lighthouse); Firefox and WebKit; visual regression; image (Trivy, SBOM); generated code; workflows; spec reference. The
authorization matrix (`harness/authz-matrix.txt`, `cmd/rubrel/authz_matrix_test.go`) is part of the Go tests.

Every night (`.github/workflows/nightly.yml`): longer fuzzing, Schemathesis with a new seed, load, ZAP, a database
outage, the flaky-test rerun, and the authorization and traceability reports.

Gaps:

1. **The nightly load gate fails on some nights** (17, 18, 21 and 22 December), each time on the media
   list. Four "Priority" issues are open for it (#139, #141, #142, #143).
2. **The flaky-test job has no Valkey or S3 service**, so its Go part fails in CI whatever the tests do (runs of 26 and
   27 December read). It is not blocking, so the failure hides real flaky tests.
3. `tools/failures.sh` only simulates a database outage. Its comment says that Valkey and external storage are not part
   of the product; they are now, and have no case.
4. The admin-session routes (webhooks, help, templates, locks, import, agent traffic) are outside the OpenAPI document,
   so neither the authorization matrix nor Schemathesis reads them.
5. The traceability report and the pull-request check read identifiers as letters only: `F-I18N-01` is invisible to both
   (`tools/traceability.py`, `tools/check-pr-spec-ref.sh`).
6. Not built: mutation testing (Gremlins), AI evaluations and agent guardrails (with lane O), log-content tests, the
   upgrade scenario, SLO monitoring, the extension-point catalog. imgproxy is tested against a fake.

Milestones: the POC criterion of `GETTING-STARTED.md` step 2 is met. One test follows the server's
side of it (`cmd/rubrel/journey_test.go`) and the browser tests cover the screens against a simulated API: no test joins
the two, and no review by the maintainer is recorded. **Alpha** (MVP scope with the full harness)
is not met: lanes E and F, and the gaps above. Beta (three pilot sites) and the v1.0 readiness list are open.

## Documents still stale

Not corrected here, and not to be used as status: `README.md` (says shadcn/ui is not initialized and only Chromium is
tested), the stack and ADR tables of `docs/specs/Technical.md`, the summary table of `docs/MEASUREMENTS.md` (binary of
29 MB, before Laravel Go), the tool list of `docs/MCP.md` (no `createTranslation`), and in `Editor-Gutenberg-parity.md`
the rows outside "Editor chrome" for media blocks, block locking and per-breakpoint styles.

# Backlog

Order is by the Vision scope table: unfinished MVP rows first, then v1.0, then *Later*. Sizes: **S** one PR under about
400 lines, **M** two to four PRs, **L** five or more. "Review" marks a sensitive zone of `AGENTS.md` that the owner must
review; harness and ADR changes are protected zones too. Lane letters are stable: ADRs and skills cite them.

## Shared hot spots (every lane must plan around them)

- **Go coverage 97.0, a ratchet.** New Go code ships with tests at 97 percent or better, or the lane lowers the total.
  Never edit `harness/coverage.txt` to fit.
- **Admin size budgets, `admin/.size-limit.json`** (protected; every lane that adds admin code edits it, so rebase often
  and add only your own lines): entry chunk 65 kB, `AdminApp` 10.61 kB, block editor 150 kB, alone and together with the
  shared ProseMirror chunk. Nothing may land in the editor chunk, only in lazy chunks.
- **Migrations** from 0024. Numbers 0015 to 0018 and 0021 were reserved and never used: do not fill them, since databases
  already hold 0023. `CREATE INDEX CONCURRENTLY` cannot run inside a migration: follow
  `core/content/postgres/indexes.go`.
- **ADRs** from 0092. New ADRs are *Proposed*; `docs/adr/README.md` is touched by all, so add your row last.
- Generated and wiring files several lanes touch: `api/openapi.json` (regenerate, do not hand-merge),
  `core/server/server.go`, `cmd/rubrel/run.go` and `site.go`, `admin/src/admin/AdminApp.tsx` and `router.ts`,
  `admin/src/i18n/en.ts`, `admin/e2e/a11y.spec.ts` (screen list), `core/capability` registry.

## Open lanes

| Lane | Scope | Size | Review | Depends on |
| --- | --- | --- | --- | --- |
| W Owner actions | now | S | Owner | none |
| A Harness gaps | MVP | M | Yes (harness) | none |
| E Authentication: 2FA, OIDC | MVP | L | Yes (auth) | built, to review |
| F Compiled modules, the rest | MVP | M | Yes (extension execution) | none |
| M Production wiring, the rest | MVP | M | Yes (limits, storage) | none |
| N Laravel Go adoption, the rest | MVP | L | Yes, by layer | none |
| L Editor, the rest | MVP | M | No | CSP decision for embeds |
| O AI layer | v1.0 | L | Yes (providers) | owner decisions |
| R Site skills, agents, AI Act | v1.0 | L | Yes | O, a job queue (N) |
| U Schema files, SDK, MCP media tools and Apps | v1.0 | M | Yes (MCP) | none |
| V Related entries, search by meaning | v1.0 | M | No | O for embeddings |
| Q Multilingual, the rest | v1.0 | M | No | O for translation |
| X Privacy and operations | v1.0 | M | Yes (personal data) | none |

**A. Harness gaps (M).** The six gaps of "Harness" above, in that order. Start with the media list: find why the same
commit answers in 74 ms one night and in more than 600 ms another (compare the query plans on the seeded database), and
give the flaky-test job the services of the `go` job of `ci.yml`. Then the unexplained browser gaps, each a possible
product bug.

**E. Authentication, F-USR-02 (L).** The owner delegated the decision: passkeys first, authenticator apps for the other
sign-ins (built, ADR 0096), passwords with Argon2id (built, ADR 0097), then OIDC through a vetted library (built,
ADR 0097), both off by default. Review: yes, strictest.

**F. Compiled modules, the rest, F-EXT-01 (M).** Built: `core/extension` with manifest, acceptance, events, filters,
interceptors, services, tasks, actions and help, the generated catalog and the "Extension points" screen (ADR 0100). Left:
collections, blocks, routes, admin screens and migrations given by a module, each a new kind of capability; a public
package so that a site builds its own `main` instead of editing `cmd/rubrel/modules.go`; more points as features need them.
Review: yes.

**M. Production wiring, the rest (M).** Built: Valkey for limits, lockout and page cache, S3 storage, trusted proxies,
images, SBOM, release workflow, `/health`, traces (ADR 0083, 0087), metrics and idle memory (ADR 0101). Left: a first
version tag, which is the first run of the signing workflow; imgproxy tested for real; uploads in progress still need
sticky sessions or a shared volume (`docs/DEPLOYMENT.md`).

**N. Laravel Go adoption, the rest (L).** Done: application, commands, traces, events. Left: cache store and locks,
database and migrations, queues, mail (no SMTP transport in the framework), authentication, authorization, storage,
server. Each with its bridge in `docs/LARAVEL-GO.md`, section 3. Queues come before lanes O and R; mail unlocks rights
and workflow notices by email.

**L. Editor, the rest (M).** Callout, embeds (provider allowlist and CSP, ADR needed), video and audio blocks close
F-EDIT-01; then the open parity rows. Also here: block locks inside repeaters and collections that start from a
template. Each in a lazy chunk. No Gutenberg code, styles, icons or text (ADR 0010).

**O. AI layer (L).** `ai_jobs`, provider settings (keys encrypted in the database), budgets, `TaskRunner` with the seven
tasks, profiles per task, outputs validated against JSON Schema, consent before any data leaves (F-IA-05), per-entry and
per-block AI marks (F-IA-04, F-IA-09), suggestions with a diff to approve (F-IA-02), evaluation sets in the harness.
Requests leave through `core/outbound`. Then media analysis (F-MED-04), natural-language media search, the help assistant
(F-AIDE-03) and assisted translation. Review: yes. Owner decisions: provider list, key storage.

**R. Site skills, agents, AI Act (L).** `agents`, `agent_runs`, skills as versioned entries (F-IA-07), MCP resources and
prompts, the agent templates, the "To rework" queue, triggers, run log with replay and undo, AI Act notice, C2PA reading
and the transparency tests. After O and F. Multi-step agents, A2A and commerce stay *Later*.

**U. Schema files, SDK, MCP (M).** Schema export and import as files for Git (done, ADR 0094), TypeScript SDK generated from
OpenAPI (REST client done, ADR 0095; `View` types done, ADR 0104), media MCP tools (F-IA-03; reading
done, ADR 0074), approving a draft from an MCP App (refused, ADR 0104: the server cannot tell a person from the model), WebMCP tools declared by the theme (waits for browsers, ADR 0104), an MCP client for the admin.

**V. Related entries, F-RECH-03, and search by meaning, F-RECH-02 (M).** `embeddings` (`halfvec`, HNSW) behind the
existing `VectorSource`. Pins, exclusions and shared terms are built and need no migration (ADR 0093); left, after O:
a `content.RelatedRanker` on embeddings.

**Q. Multilingual, the rest (M).** French admin strings (done, ADR 0103), a language filter in the entry list, a language
switcher in the themes, an "out of date" mark on translations; assisted translation as a draft after O.

**X. Privacy and operations (M).** ADR 0101. Done: export and erasure of a person's data, retention, backup and restore
scripts with a drill, an upgrade drill, metrics and example SLO alerts. Left: an admin screen for export and erasure,
dashboards.

Also v1.0, not laned: the French documentation, the RGAA audit, the external security audit. *Later*: multisite, premium
workflow, WASM plugins and registry, agentic commerce, GraphQL.

## Closed lanes

What each left open is in the tables above.

| Lane | Built in |
| --- | --- |
| B Site search | ADR 0076, migration 0010 |
| C Webhooks and outgoing guard | ADR 0077, migration 0011 |
| D Help API and tours | ADR 0079, migration 0012 |
| G Templates and block locks, K soft locking | ADR 0080, migration 0013 |
| H Palette runs capabilities | ADR 0056 |
| I Developer skills and project template | `.agents/skills/`, `templates/project/` |
| J Content model gaps | ADR 0078 and 0082, migration 0014 |
| P Media v1.0 | ADR 0090, migration 0022 |
| S Web Bot Auth | ADR 0085, migration 0019 |
| T WordPress import | ADR 0084, migration 0020 |

Lanes A, L, M, N and Q were built in part (ADR 0075, 0048, 0083 and 0087, 0059 and 0088, 0091): only the rest is above.

## W. Owner actions (now)

1. **Protect `main`.** The repository is public and `main` has neither branch protection nor a ruleset: a red gate does
   not block a merge. Require a pull request and the eleven checks. Leave the code-owner review for when
   agents push from an account of their own: today every pull request is opened by the owner, who cannot approve it.
2. **`.github/CODEOWNERS`** lists the harness, migrations, dependencies and ADRs, not the sensitive code that now
   exists. Add `core/auth/`, `core/permission/`, `core/capability/`, `core/entrycapability/`, `core/mcpserver/`,
   `core/publishing/`, `core/media/`, `core/outbound/`, `core/webhooks/`, `core/botauth/`, `core/wpimport/` and
   `SECURITY.md`.
3. **Review the 36 proposed ADRs**; the code already rests on them. ADR 0083 has no row in the status table of
   `docs/adr/README.md`.
4. **Decide**: AI providers and key storage (lane O); the open
   Rendering questions; the CLA, without which `CONTRIBUTING.md` cannot say how outside code is accepted; the logo.
5. **Vulnerability response times.** `Harness.md` and the Vision promise a fix within 72 hours for a critical flaw, and
   `Harness.md` a dedicated address. `SECURITY.md` promises neither: confirm it, or fund the promise.
6. **GitHub settings**: turn on secret scanning and push protection (both off). Private vulnerability reporting is on.
7. **Close the nightly issues** #139, #141, #142 and #143 once the media list is understood (lane A).

## Suggested order

Now, in parallel: **W**, **A**, **F**, **U**, **L**. Then **M** and **N** (queues first), and **E** after its decision.
v1.0: **O** first, then **R**, **V** and the rest of **Q**; **X** before the first pilot site.

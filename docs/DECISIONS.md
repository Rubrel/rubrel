# Decisions made (December 2026)

Each row will become an ADR in the repository. Details and sources are in the preliminary study and the project dossier.

## Foundation

| Topic | Decision | Why |
| --- | --- | --- |
| Language and framework | Go with Laravel Go (beta, announced on 2 December 2026) | Single binary, safety, more pragmatic than the Rust variant; to be isolated behind our interfaces while it is in beta |
| Database | PostgreSQL: JSONB for content, pgvector for semantic search | Flexible model without a table per type; pgvector available on request at Clever Cloud (support ticket) |
| Cache and queues | Valkey | Redis-compatible, BSD license |
| Content model | Hybrid schema: stored in the database, versioned, declarable in Go, exportable to files | Editing in the admin and tracking in Git; inspired by Statamic, without flat files |
| Field contract | A field type = 6 points (schema, storage, validation, admin rendering, API rendering, help) | Consistency of the field API |

## API and AI

| Topic | Decision |
| --- | --- |
| Public API | Huma (MIT, generated OpenAPI 3.1); REST + webhooks in the MVP, GraphQL later |
| Validation | santhosh-tekuri/jsonschema |
| MCP | Official MCP SDK for Go; reading and drafts in the MVP |
| AI | Organized by task (writing, translation, vision, embeddings, classification, checking, help) with model profiles; multi-provider gateway (Bifrost); writes as drafts only |

## Capabilities, skills and agents (December 2026 technology watch)

| Topic | Decision | Version |
| --- | --- | --- |
| Capability registry | Every exposed action (MCP, ⌘K palette, agents, WebMCP) is declared once in a typed registry, modeled on the WordPress Abilities API | MVP |
| MCP | Target the 2026-07-28 specification (stateless core); MCP Apps to approve drafts from Claude or ChatGPT | MVP / v1.0 |
| Developer skills | `AGENTS.md` and skills (Agent Skills format) shipped with the project templates | MVP |
| Site skills | Editorial guidelines, tone, SEO, procedures as SKILL.md, stored as versioned entries, applied by the assistant and exposed over MCP | v1.0 |
| Site agents | Dedicated role + skills + capabilities + budget + triggers; result always a draft; run log | v1.0 |
| Agent reading | Negotiated Markdown (`Accept: text/markdown`), `llms.txt`, Content Signals; WebMCP for theme forms | MVP / v1.0 |
| Agent traffic | Web Bot Auth verification, per-agent policy and statistics | v1.0 |
| AI Act art. 50 | AI traceability per entry and per block, displayable notice, C2PA in the media library | v1.0 |
| Later | Custom multi-step agents, A2A, agentic commerce (UCP/ACP) via a module | — |

## Editing and rendering

| Topic | Decision |
| --- | --- |
| Content editor | One block editor for every content type (10 December 2026, replaces Plate for articles + Puck for pages): Tiptap (MIT) on ProseMirror, extended with Rubrel layout blocks (columns, group, section, theme blocks), a block registry derived from JSON Schema, a shadcn inspector, drag and drop, `/` menu and Markdown shortcuts; experience modeled on Gutenberg, whose GPL packages are excluded |
| Site rendering | Both engines, chosen by the theme: React SSR as the reference, templ as the second engine, plus headless mode |
| Media | imgproxy (transformations), tusd + Uppy (resumable upload) |
| Search | Bleve or Meilisearch CE for full text, pgvector for meaning |
| Extensions | Compiled Go modules in the MVP; isolated WebAssembly plugins (wazero, capability manifest) later |

## Admin interface

| Topic | Decision |
| --- | --- |
| Foundation | React + Inertia + shadcn/ui (Radix, cmdk), Lucide icons (stroke 1.5) |
| Guided tours | driver.js (MIT), not Shepherd or Intro.js (AGPL) |
| Brand | Rubrel: paper and ink, cinnabar #B8361A, Bodoni Moda (editorial), Schibsted Grotesk (interface and logo), IBM Plex Mono (data) |
| v1 options | "Ink" dark theme, bilingual FR/EN, adjustable density, client customization limited to `--primary` |
| Logo | Geometric icon (R in reserve: stem, block bowl, slanted leg) and "rubrel" in Schibsted Grotesk 700; proposal to be approved, replaces the "lettrine" logo (knocked-out L + block) |

## Structure

| Topic | Decision |
| --- | --- |
| Backer | RuBee; development on Olivier's personal time, without AmphiBee resources |
| License | MIT core; premium modules under a RuBee commercial license; trademark in RuBee's name; CLA for contributions |
| Name | Rubrel (10 December 2026), from *rubrica*, the red ink of rubrics. "Lettrine" dropped: GitHub organization taken, an iOS app and a LaTeX package with the same name. GitHub organization created ([github.com/Rubrel](https://github.com/Rubrel)); .com, .dev, .io and .fr domains and the npm name were free on 10 December 2026, to be reserved; trademark filing to do |

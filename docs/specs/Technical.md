# Technical specifications

## Overall architecture

&#91;embedded content: overall architecture · 4 entry points, 1 service layer, 6 modules, 4 external services\]

Four entry points, a single service layer: permissions, validation and the audit log apply the same way, whether the request comes from an editor, a front end or an agent. Core modules use the same extension API as third-party modules.

## Code principles

Guiding line: **code in the Laravel spirit**. It must be fluent, read like a sentence and say what it does. A developer opening a file for the first time must understand the intent without reading the implementation. These principles apply to the core, to modules, to the admin and to code produced by agents. They are checked in review and, when measurable, by the harness.

### Code that speaks

- **Fluent, expressive APIs** for everything module and theme developers handle: content queries, schema declaration, routes, jobs, hooks. Methods chain in the order you think, and the final call executes.
- **Names that state the intent**: `Published()`, `Latest()`, `ForLocale("fr")`, `Required()`, rather than boolean parameters or anonymous options. A boolean argument is a warning sign: it often hides two methods.
- **Convention over configuration**: sensible defaults, and configuration only to depart from them. A minimal module fits in a few lines.
- **The common case in one line, the rare case possible**: the simple API first; low-level access stays available, never imposed.

Example of the intended direction (to be adjusted to the actual Laravel Go APIs):

```go
// Declare a collection
schema.Collection("articles").
    Label("Articles").
    Fields(
        field.Text("title").Required().Localized(),
        field.RichText("body").Localized(),
        field.Relation("category").To("categories"),
    ).
    Help("articles.collection")

// Read entries
articles, err := content.Query(ctx, "articles").
    Published().
    ForLocale("fr").
    Where("category.slug", "renovation").
    Latest().
    Paginate(20)
```

### Idiomatic Go, no magic

The Laravel spirit must not cost what makes Go strong:

- **Explicit errors**: no `panic` in business code; a fluent chain returns its error at the final call, never midway.
- **`context.Context` as the first argument** of everything that does I/O.
- **No hidden global state**: no facades that hide dependencies; services are injected and testable. A global shortcut is accepted only if it is provided by Laravel Go itself and documented.
- **Small interfaces** defined where they are used, strong typing, generics when they avoid real duplication.
- **No reflection to make things "pretty"**: prefer code generation (from the schema) to runtime magic.

### DRY

- **A single source for each rule**: JSON Schema for fields and validation, tokens for the brand guidelines, translation files for text. Admin, API, MCP, help and tests derive from them.
- **Generate rather than copy**: TypeScript client, MCP tools, admin forms, OpenAPI documentation and authorization tests are generated, never written twice by hand.
- **Rule of three**: logic repeated three times becomes a shared function, component or helper. Before two, do not abstract in anticipation.
- **Shared components on the admin side**: a screen is composed of existing components (shadcn/ui, Rubrel components); a new need enriches a component rather than duplicating one.
- **Enforced by the harness**: duplicate code detection (`dupl` for Go, `jscpd` for the front end) with a blocking threshold; every exception is justified in the PR.

### Readability

- Everything in the repository is in English (ADR 0036); user documentation is published in English and French.
- Short functions, a single level of abstraction per function, early return rather than nesting.
- A comment explains the why, never the what.
- `gofmt`, `golangci-lint` and Prettier without exception; style is not debated in review.

## Stack and building blocks

| Layer | Choice | License | Role |
| --- | --- | --- | --- |
| Foundation | Laravel Go (beta) | To be checked | Routing, auth, sessions, queues, durable workflows, Inertia, Reverb |
| Language | Go (current stable version) | BSD | Single binary |
| Database | PostgreSQL + pgvector | PostgreSQL | Content in JSONB, full text, vectors |
| Cache and queues | Valkey (Redis-compatible) | BSD | Full-page cache, locks, queues |
| Public API | Huma | MIT | REST, OpenAPI 3.1, validation |
| Validation | santhosh-tekuri/jsonschema | Apache-2.0 | JSON Schema 2020-12 validation |
| MCP | Official MCP Go SDK, specification 2026-07-28 | Apache-2.0 / MIT | MCP server and client |
| AI | In-house "tasks" layer; Bifrost as an option | Apache-2.0 | Multi-provider |
| Images | imgproxy (separate service) | MIT | Resizing, conversion, signed URLs |
| File upload | tusd + Uppy | MIT | Resumable upload to S3 / Cellar |
| Plugins | wazero | Apache-2.0 | Isolated WebAssembly execution (after v1.0) |
| Admin | React, Inertia, shadcn/ui, Radix, cmdk, driver.js | MIT | Administration interface |
| Editing | Tiptap on ProseMirror, one block editor for all content (ADR 0037) | MIT | Editor |
| Front end | React SSR (reference), templ + templUI (second engine) | MIT | Theme rendering |
| Search for large sites | Meilisearch Community Edition (module) | MIT | Hybrid search |

## Data model

The content schema is versioned data, not a table structure: adding a field never modifies the database. Entries live in a generic table with their fields in JSONB.

| Table | Content | Key points |
| --- | --- | --- |
| `schema_definitions` | Collections, blueprints, field sets, classifications, globals, menus, media libraries | JSON definition, version, origin (admin or module), lock if declared by a module |
| `schema_revisions` | Schema history | Full schema snapshot per version (diffs are derived), author, date; enables undo by republishing an older version |
| `entries` | All entries | `collection`, `blueprint`, `schema_version` (the schema version `data` was validated against), `slug`, `status`, `locale`, `author_id`, dates, `data` (JSONB), `search` (tsvector), `deleted_at` |
| `entry_revisions` | Entry revisions | `data` snapshot, human or agent author, reason |
| `entry_relations` | References between entries, terms and media | Source, field, target, order; feeds reverse links |
| `terms` | Classification terms | Tree (parent, path), `data` JSONB |
| `assets` | Media | File, technical metadata, `data` JSONB, perceptual hash, usage rights |
| `embeddings` | Vectors | Target object, model, dimension, `halfvec` vector, HNSW index |
| `users`, `roles`, `permissions` | Users and permissions | Passkeys, 2FA, permissions per collection, field and action |
| `api_tokens` | API and MCP tokens | Scope, expiry, hash only (never the token in clear) |
| `audit_log` | Audit log | Actor (human, token, agent), action, target, before/after; append-only table |
| `ai_jobs` | AI jobs | Task, profile, cost, status, proposed result |
| `help_entries` | Contextual help | Key, role, language, content, origin (module or site) |
| `extensions` | Installed extensions | Manifest, version, accepted capabilities |
| `agents` | Site agents | Source template, role, skills, allowed capabilities, model profile, budget, triggers |
| `agent_runs` | Agent runs | Trigger, steps, capabilities called, cost, proposed result, status; append-only table |

**Promoted fields.** A field marked "indexed" in the admin gets B-tree expression indexes on the JSONB value (one for the working copy, one for the published copy), created in the background (`CREATE INDEX CONCURRENTLY`) by the application rather than by a migration, which cannot run it (ADR 0078, which explains why not a generated column). A GIN index covers the other queries on `data`.

**Multilingual.** One entry per locale, linked by a group identifier; shared fields are copied on save.

**Content migrations.** Renaming a field or changing its type generates an explicit data migration, dry-run tested before execution.

## API and integrations

All interfaces (admin, public API, MCP, import) go through **the same service layer**, which applies permissions, validation, hooks and the audit log. None of them talks directly to the database.

- **Public REST API** under `/api/v1`, described in OpenAPI 3.1 generated from the schema on every change, served with Huma.
- **A single query grammar** for all collections: `filter` (JSON: `eq`, `ne`, `in`, `contains`, `gt`, `lt`, `between`, `near`), `fields`, `sort`, `include` (relation depth, maximum 3), `locale`, cursor pagination.
- **Errors** in Problem Details format (RFC 9457), identical everywhere.
- **Authentication**: session for the admin; scoped tokens for the API and MCP; rate limiting per token and per IP.
- **Versioning**: the `v1` prefix never breaks; breaking changes go through `v2` with a six-month overlap period.
- **Signed webhooks** (HMAC) on create, update, publish, unpublish, delete; automatic retries with increasing delay.
- **MCP server** generated from the schema (one tool per collection and per action), over HTTP transport, with the token's permissions; writes create drafts.
- **MCP client**: the admin assistant can call MCP servers declared by the technical administrator.
- **TypeScript SDK** generated from the OpenAPI for headless front ends.

## Rendering and themes

The core exposes a **rendering interface**; a theme chooses its engine. Entries stay typed JSON (ProseMirror block tree, ADR 0037), never stored HTML.

The implementation plan, its milestones and the proposed ADRs 0038 to 0041 are in [Rendering.md](Rendering.md).

| Engine | Status | For what | Cost |
| --- | --- | --- | --- |
| React SSR (Inertia) | v1 reference | Rich themes; same components as the editor's block preview | Node runtime for server rendering |
| templ | Second engine (v1.0) | Performance-oriented themes, 100% Go | Each block in two versions |
| Headless | From the MVP | Existing Next.js front ends | The front end is the project's responsibility |

- **A block** = a schema (fields, validation) + one renderer per engine + an editing component. The templ version of the core blocks is generated by agents, then checked by cross-rendering tests (same expected normalized HTML).
- **A theme** = blocks, templates per collection, Tailwind styles, its own contextual help; packaged as a module.
- **Full-page cache** in Valkey, invalidated by tags on publishing (affected content, terms, menus and globals).
- **AI-readable output** generated by the core: `llms.txt`, a Markdown version of each page, structured data.
- **Content negotiation**: a request with `Accept: text/markdown` receives the Markdown version of the page (rendered from the block tree, not converted from the HTML), with the `Vary: Accept` header. `llms.txt` and the `robots.txt` Content Signals are generated from the settings.
- **WebMCP**: a theme can declare its forms (search, contact, sign-up) as WebMCP tools, through the declarative API, as progressive enhancement; each tool maps to a public capability in the registry.

## AI, media and search

**Task-based AI layer.** Business code calls a `TaskRunner` interface with a task (`write`, `translate`, `vision`, `embed`, `classify`, `review`, `help`). The configured profile decides the provider and the model. Each call records cost, duration and result in `ai_jobs`, and stops if the site budget is reached. Outputs are validated against a JSON schema before any use.

**Asynchronous processing.** Everything slow goes through Laravel Go queues, with retries:

1. Media upload finished → extraction of metadata and hash → vision analysis → vectorization → suggestions awaiting validation.
2. Entry published → update of full text and embeddings → recalculation of related entries → cache invalidation → webhooks.
3. Embedding model change → progressive reindexing, the old index staying active until completion.

**Images.** Files go directly to object storage via tusd. imgproxy serves them resized from URLs signed by the CMS, behind the CDN.

**Search.** `SearchIndex` interface with PostgreSQL (full text + pgvector, rank fusion) as the default implementation; Meilisearch as a module for large sites.

## Extensions

A single extension API, two execution modes:

- **Go modules** (MVP): Go packages imported at compile time, registered at startup via `cms.Register(module)`. They can ship React components for admin slots.
- **WebAssembly plugins** (after v1.0): run by wazero, with no direct access to the system, the database or the network. Each accepted capability becomes a host function; everything else is denied. Memory and execution-time limits per call. Admin interface declarative only (forms generated from fields).

**Manifest** (`extension.json`): identifier, version, core compatibility, signature, contributions, requested capabilities, migrations.

**Extension points**: collections and schema, field types, blocks, synchronous hooks (`entry.validate`, `entry.beforeSave`), asynchronous events (`entry.published`, `asset.uploaded`), scheduled tasks, API routes, admin slots, help entries, AI tasks, MCP tools, ⌘K palette commands.

**Design rule**: the core itself is written as a set of modules using this public API. If a core feature needs private access, the extension API is incomplete.

### Events, filters and overrides

The equivalent of WordPress hooks (actions and filters), typed. Four mechanisms, from the lightest to the deepest:

| Mechanism | Equivalent | Use | Can block |
| --- | --- | --- | --- |
| Events | `do_action` | React to something that happened (publishing, media import); synchronous or queued | No |
| Filters | `apply_filters` | Modify a value in passing (SEO metadata, a block's HTML, admin form fields, query) | No |
| Interceptors | Laravel middleware | Wrap a sensitive operation (validation, save, publishing): reject it with an explicit error or act before and after | Yes |
| Service container | Laravel container | Replace an entire implementation (search, storage, email) | — |

```go
// Event: react to a publish, queued
events.On(entry.Published{}, func(ctx context.Context, e entry.Published) error {
    return newsletter.Notify(ctx, e.Entry)
}).Queued()

// Filter: typed, ordered by priority, never changes the value's type
filters.Add(seo.Meta, func(ctx context.Context, m seo.MetaData, e *entry.Entry) seo.MetaData {
    m.Title += " | Atelier Nord"
    return m
}).Priority(20)

// Interceptor: reject a publish
interceptors.Around(entry.Publish, func(ctx context.Context, op entry.PublishOp, next entry.PublishFunc) error {
    if op.Entry.MissingAltText() {
        return errs.Rejected("images without alt text")
    }
    return next(ctx, op)
})

// Container: replace a service
app.Bind[search.Index](meilisearch.New)
```

- **Declared by the core**: each event, filter and interceptor is a Go type declared once, with its documentation; no string names. Modules declare theirs the same way.
- **Deterministic order**: priority, then module registration order; file loading order has no effect.
- **Generated catalog** from the code: documentation, a skill for agents and an "Extension points" page in the technical admin.
- **Traceability**: in debug mode, the profiling bar lists for each request the filters and interceptors applied, their source module and their duration.
- **Security**: no filter or interceptor bypasses permissions, which the service layer applies before and after them. WebAssembly plugins only access the events and filters declared in their manifest.
- **Capabilities**: each capability in the registry emits its events and accepts its interceptors (`capability.Before`, `capability.After`); extending a capability also extends what MCP and agents do with it.
- **Themes**: a child theme can replace a block's rendering or a collection template, modeled on the WordPress template hierarchy.

## Capabilities, skills and agents

### Capability registry

Every action exposed outside the code (admin, API, MCP, ⌘K palette, agents, WebMCP) is first a **capability** declared in a single registry, modeled on the WordPress 6.9 Abilities API:

```go
capability.Register("entries.create-draft").
    Label("Create a draft").
    Input(schema.Ref("entry-draft")).
    Output(schema.Ref("entry")).
    Permission("entries.write").
    Expose(capability.MCP, capability.Palette, capability.Agents).
    Handle(drafts.Create)
```

- Inputs and outputs described in JSON Schema, permissions checked by the service layer, automatic audit log.
- The MCP server, the ⌘K palette and agents read the registry: no tool is written by hand for a given surface.
- Modules declare their capabilities through the same API; WebAssembly plugins will too, later.

### Skills

- **Format**: Agent Skills (folder with `SKILL.md`: name, description, instructions, references), a standard now carried by the Agentic AI Foundation.
- **Site skills**: stored in a versioned system collection, editable in the admin, also provided by modules or themes. Only the name and description are loaded up front; the body is read when the task calls for it (progressive disclosure).
- **Exposure**: the internal assistant and site agents apply them; the MCP server publishes them as resources and prompts for external agents.
- **Security**: a site skill contains no executable script; it can only reference capabilities in the registry, with the caller's permissions.

### Site agents

An agent = a dedicated role + skills + a list of allowed capabilities + a model profile + a budget + triggers.

- **Execution**: Laravel Go durable workflows (recovery after failure, timeout, cap on steps and cost per run).
- **Loop**: the agent calls registry capabilities through the `TaskRunner` layer; it can neither publish, nor delete, nor modify settings or permissions.
- **Untrusted input**: entries, media and pages read by the agent are tagged as data; no instruction found in them widens its permissions.
- **Traceability**: `agent_runs` table (agent, trigger, steps, capabilities called, cost, result, author of the configuration); every draft produced is marked "AI-generated" (AI Act).
- **Later**: custom multi-step agents, agents provided by modules, A2A agent card to expose them.

### Agent traffic on the public site

Verification of Web Bot Auth signatures (HTTP Message Signatures, RFC 9421) at the middleware level; policy per agent operator (allow, limit, block) and statistics in the admin. Pay-per-request (HTTP 402) stays out of scope.

## Technical security

Target standard: **OWASP ASVS level 2**. The measures below are requirements, each covered by a test or a harness check.

- **Authentication**: passkeys (WebAuthn), password hashed with Argon2id + TOTP 2FA, OIDC SSO (built so far: passkeys, tokens and TOTP, ADR 0096); progressive lockout after failures; revocable sessions; re-authentication before sensitive actions.
- **Authorization**: deny by default; each service checks the permission for the collection, the field and the action; authorization tests generated for every route and every MCP tool.
- **Input**: all data validated against the JSON Schema; parameterized SQL queries only; rich text stored as JSON and rendered through a tag allowlist.
- **Output**: contextual escaping by default; strict security headers (CSP with nonces, HSTS, `X-Content-Type-Options`, `Referrer-Policy`, `Permissions-Policy`).
- **Files**: type checked by content, never served from the application; SVGs sanitized; no uploaded file can be executed.
- **Immutable production**: read-only binary, no code or theme modification from the admin.
- **Secrets**: environment variables only; API tokens stored as hashes; AI provider keys encrypted in the database.
- **AI**: entries and media treated as untrusted data in prompts; AI acts only with the permissions of the user or the token; no destructive action possible via MCP.
- **Outgoing requests** (webhooks, import, MCP client): protection against server-side request forgery (SSRF), allowlist of hosts, blocking of internal addresses.
- **Supply chain**: locked dependencies, scanned on every build; signed releases with provenance; SBOM published with every release.

## Infrastructure, deployment and operations

**Reference hosting: Clever Cloud.** The application runs as a binary (or Docker image), managed PostgreSQL with pgvector enabled on request to support, Valkey for cache and queues, Cellar (S3) for media, imgproxy as a separate application behind the CDN. The binary stays portable to any host (Infomaniak, AWS, dedicated server).

**Environments**: local (Docker Compose), integration (every pull request), staging, production.

**Repository and CI**: RuBee repository, separate from AmphiBee infrastructure. CI runs the full harness (Harness tab); automatic deployment to integration, manual and versioned to production.

**Deployment**: zero downtime (new instance, health check, switchover); migrations compatible with both the old and the new version (add first, remove in the next version); rollback in one command.

**Observability**: OpenTelemetry for traces, metrics and structured logs; `/health` and `/ready` endpoints; dashboards for the performance targets; alerts on error rate, p95 latency, queue, AI budget.

**Backups**: daily database backup and object storage versioning; restore automatically tested every month in a disposable environment.

## Architecture decisions (ADR)

Each structural decision is recorded in `docs/adr/` (context, options, decision, consequences). Agents read them before any task and cannot contradict them without a new ADR approved by Olivier.

| No. | Decision | Status |
| --- | --- | --- |
| 0001 | Laravel Go as the application foundation | Accepted |
| 0002 | PostgreSQL only (JSONB, full text, pgvector) | Accepted |
| 0003 | Hybrid schema versioned in the database, file export | Accepted |
| 0004 | JSON Schema as the single source (validation, admin, API, MCP) | Accepted |
| 0005 | Huma for the public API, isolated behind our layer | Accepted |
| 0006 | Puck for pages, Plate for articles | Superseded by 0037 (one block editor, Tiptap) |
| 0007 | React SSR as the reference engine, templ as the second engine | Accepted |
| 0008 | AI by tasks and profiles; AI writes as drafts | Accepted |
| 0009 | Extensions: Go modules, then WebAssembly plugins (wazero) | Accepted |
| 0010 | MIT license for the core, compatible dependencies only | Accepted |
| 0011 | API query grammar and error format | Accepted (`docs/adr/0011-api-query-grammar-and-error-format.md`) |
| 0012 | Cache and invalidation strategy | Accepted (`docs/adr/0012-cache-and-invalidation-strategy.md`) |
| 0013 | Permission and token model | Accepted (`docs/adr/0013-permission-and-token-model.md`) |
| 0014 | Single capability registry, source of MCP tools, the ⌘K palette, agents and WebMCP | Accepted (`docs/adr/0014-single-capability-registry.md`) |
| 0015 | Skills in Agent Skills format, stored as versioned entries | Accepted (`docs/adr/0015-site-skills-in-agent-skills-format-stored-as-entries.md`) |
| 0016 | Site agents: a role's permissions, mandatory draft, durable workflows | Accepted (`docs/adr/0016-site-agents-dedicated-role-mandatory-draft-log.md`) |
| 0017 | Typed extension points: events, filters, interceptors and service container | Accepted (`docs/adr/0017-typed-extension-points.md`) |

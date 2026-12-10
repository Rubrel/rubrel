# Rubrel — project dossier

Dec 10, 2026 · @Olivier

## Summary

The project aims at an open-source CMS in Go (Laravel Go + PostgreSQL), designed for AI, as flexible as WordPress, secure by design and pleasant to use. It is developed by Olivier on his personal time and backed by RuBee. The core will be under the MIT license, with premium modules under a commercial license.

The dossier has four tabs:

| Tab | Content | For whom |
| --- | --- | --- |
| Vision and functional | Positioning, personas, scope per version, functional specifications, non-functional requirements, milestones, risks | Associates, partners, future pilot customers |
| Technical | Architecture, stack, data, API, rendering, AI, extensions, security, infrastructure, architecture decisions | Developers, agents |
| Agent-driven development | Repository organization, work cycle, agent roles, guardrails, measurement | Olivier and the agents |
| Harness | Automatic control gates: quality, security, performance, reliability, accessibility, AI, compliance; production release criteria | Everyone |

The rule that structures the whole project: **a single schema, described in JSON Schema, from which the admin, the API, validation, help and AI tools derive**. The rule that structures development: **no code, human or agent, is merged unless all harness gates are green**.

This dossier builds on the preliminary study of December 10, 2026 (choice of building blocks, comparisons, sources).

## Vision and positioning

**Vision: the CMS you can hand at once to an editor, a developer and an AI agent, with no compromise on security.**

### The problem

- **WordPress** remains the reference for its flexibility (content types, taxonomies, extensions), but its attack surface comes mostly from third-party plugins, its admin gets cluttered and its data model (key-value metadata, serialized HTML) lends itself poorly to AI.
- **Headless CMSs** (Payload, Strapi, Sanity) are modern but leave the site and the editorial experience to the project.
- **EmDash** (Cloudflare) targets the same audience with isolated plugins and an MCP server, but in TypeScript/Astro, without a visual page builder, and designed first for the Cloudflare ecosystem.

### The value proposition

| For | The CMS brings |
| --- | --- |
| Editors | A clean admin, a fluid article editor, a page builder bounded by the brand guidelines, contextual help and an AI assistant |
| Developers and agencies | A flexible content model, a consistent and self-describing API, single-binary deployment |
| AI agents | A native MCP server, a readable schema, validated writes that are always drafts |
| End clients | Security (no uncontrolled third-party code, immutable code in production), performance, European hosting possible |

### Differentiation

| Criterion | WordPress | Statamic | EmDash | Our CMS |
| --- | --- | --- | --- | --- |
| Language | PHP | PHP (Laravel) | TypeScript | Go |
| Storage | MySQL (key-value) | Flat files or database | Database | PostgreSQL (JSONB + vectors) |
| Block editor | Gutenberg | Bard / sets | No | One block editor for all content (Tiptap), layout included |
| Extensions | PHP plugins without isolation | PHP addons | Isolated plugins | Go modules + isolated WebAssembly plugins |
| Native AI | Via plugins | Partial | Native MCP | MCP + task-based AI + indexed media library |
| Extensible contextual help | Basic help tabs | No | No | Help API overridable per site |
| License | GPL | Proprietary (Pro) | MIT | MIT + premium modules |

### Business model (RuBee)

- **Free and open-source core** (MIT) for adoption.
- **Premium modules** under a commercial license: advanced AI, approval workflows, multisite, connectors (CRM, DAM).
- **Services**: managed hosting, support, migration from WordPress, training, through partner agencies including AmphiBee.
- **Later**: a SaaS offering, with billing already identified in existing Go kits.

## Roles and personas

Five default roles, each with an admin tailored to it. Roles can be modified and permissions are set per collection, per field and per action.

| Role | Who | What they do | What they do not see |
| --- | --- | --- | --- |
| Technical administrator | Agency developer | Creates collections, blueprints and fields, installs extensions, configures AI | — |
| Site administrator | Client communications manager | Manages users, settings, menus, global content, allowed AI profiles | Schema, extensions |
| Managing editor | Editorial manager | Reviews, approves and publishes all entries, manages classifications | Technical settings |
| Editor | Regular contributor | Creates and modifies their own entries, submits for approval, uses the AI assistant | Other people's entries (depending on settings), settings |
| AI agent | Internal assistant or external agent via MCP | Reads, proposes drafts, classifies media, within the limits of its token | Direct publishing, settings, users |

Reference persona for UX trade-offs: **a non-technical editor who publishes two articles a week** and must manage it without training, relying only on contextual help.

## Scope per version

The MVP corresponds to the beta open to pilot customers; v1.0 is the first version put into production for customers. The Version column can be edited directly.

| Area | Feature | Version |
| --- | --- | --- |
| Content | Collections, blueprints and field sets editable in the admin | MVP |
| Content | Hierarchical and flat classifications | MVP |
| Content | Global content and menus | MVP |
| Content | References, polymorphic references and reverse links | MVP |
| Content | Schema export and import as files for Git | v1.0 |
| Editing | Single block editor (Tiptap) for every content type: writing flow, Markdown shortcuts, `/` menu | MVP |
| Editing | Layout blocks (columns, group, section) and theme blocks locked to the brand guidelines, inspector, content-type templates | MVP |
| Editing | Revisions, drafts, scheduled publishing | MVP |
| Editing | Side-by-side live preview | v1.0 |
| Editing | Multi-step approval workflows (premium) | Later |
| Media | Media library, resumable upload, focal point, crops | MVP |
| Media | AI analysis on import, natural-language search, duplicate detection | v1.0 |
| Media | Usage rights with expiry alerts | v1.0 |
| Search | Global ⌘K search in the admin and search on the site | MVP |
| Search | Related entries by semantic similarity | v1.0 |
| AI | MCP server (read, drafts) | MVP |
| AI | Single capability registry (MCP, ⌘K palette, agents, WebMCP) | MVP |
| AI | Compliance with the MCP 2026-07-28 specification (stateless core) | MVP |
| AI | Developer skills shipped with the project templates (AGENTS.md, .agents/skills) | MVP |
| AI | Site skills: editorial guidelines, brand tone, SEO, procedures | v1.0 |
| AI | MCP Apps: review and approve a draft from Claude or ChatGPT | v1.0 |
| Agents | Site agents from templates, triggered manually, on an event or on a schedule | v1.0 |
| Agents | Custom agents, multi-step chains, agents provided by modules, A2A exposure | Later |
| Front end | Reading by agents: negotiated Markdown (Accept: text/markdown), llms.txt, Content Signals | MVP |
| Front end | WebMCP tools declared by themes (search, contact, sign-up) | v1.0 |
| Security | Web Bot Auth verification, policy and statistics per agent | v1.0 |
| Compliance | AI traceability per entry, AI Act notice, C2PA metadata in the media library | v1.0 |
| Commerce | Agentic commerce (UCP, ACP) via a module | Later |
| AI | Writing assistant, translation, alt text | v1.0 |
| AI | Model profiles per task, budgets | v1.0 |
| Help | Contextual help API, hints and help panel | MVP |
| Help | Guided tours and AI help assistant | v1.0 |
| Users | Roles, permissions per collection and per field, passkeys, 2FA | MVP |
| Multilingual | Localizable or shared fields, assisted translation | v1.0 |
| Multisite | Several sites in one instance (premium) | Later |
| SEO | Metadata, sitemap, structured data, llms.txt, redirects | MVP |
| Extensions | Compiled Go modules | MVP |
| Extensions | Isolated WebAssembly plugins and registry | Later |
| Front end | React SSR rendering and headless mode | MVP |
| Front end | Second rendering engine templ | v1.0 |
| Import | WordPress import (posts, pages, media, ACF fields, taxonomies) | v1.0 |
| API | REST + OpenAPI 3.1, webhooks | MVP |
| API | GraphQL | Later |

## Functional specifications

Each requirement has an identifier (`F-DOMAIN-NN`). The detailed specifications handed to agents (the repository's `specs/` folder) and the harness tests refer to it, which ensures traceability from the need to the test.

### Content model

- **F-CONT-01** The technical administrator creates a collection (name, slug, URL, icon, sorting by date, manual or as a tree) without writing code.
- **F-CONT-02** A collection can have several blueprints; the editor chooses the blueprint when creating an entry.
- **F-CONT-03** Field sets are reusable across blueprints; modifying a set updates every blueprint that uses it.
- **F-CONT-04** Core field types: text, long text, rich text, number, boolean, date and time, choice list, reference, media, link, color, geolocation, group, repeater, blocks, JSON.
- **F-CONT-05** Each field sets: required, default value, validation, help, conditional display, visibility per role, localizable or shared, indexed for sorting and filtering.
- **F-CONT-06** Hierarchical or flat classifications, attached to one or more collections; each term has its blueprint and its optional public page.
- **F-CONT-07** Global content (single forms) and menus (trees of internal or external links).
- **F-CONT-08** Single, multiple and polymorphic references; an entry's detail view shows where it is used; deleting a referenced entry asks for confirmation.
- **F-CONT-09** Every schema change is versioned, can be undone, and refuses changes that would lose data without an explicit migration.

### Editing and publishing

- **F-EDIT-01** "Article" mode: fluid block editor (`/` menu, drag and drop, rich blocks: callout, quote, media, call to action, embed).
- **F-EDIT-02** "Page" mode: visual page builder using only the blocks defined by the theme; page templates lockable per section.
- **F-EDIT-03** Statuses: draft, in review, scheduled, published, archived; scheduled publishing and unpublishing.
- **F-EDIT-04** Autosave, revisions compared side by side, one-click restore.
- **F-EDIT-05** Soft locking: a warning if another person is editing the same entry.
- **F-EDIT-06** Preview faithful to the theme's rendering, at three screen sizes.

### Media library

- **F-MED-01** Drag-and-drop upload, resumable, up to 2 GB per file (configurable).
- **F-MED-02** Several media libraries per site, each with its own metadata blueprint.
- **F-MED-03** Focal point, crops per format, on-the-fly WebP/AVIF conversion.
- **F-MED-04** AI analysis on import: description, alt text, keywords, suggested terms; always proposed, never imposed.
- **F-MED-05** Natural-language search, filters, smart collections (saved searches), duplicate detection.
- **F-MED-06** Usage rights: credit, license, expiry date with alert, usage listed.

### Search and related entries

- **F-RECH-01** ⌘K palette: search and actions across the whole admin, according to permissions.
- **F-RECH-02** Hybrid public search (keywords and meaning), typo-tolerant, faceted.
- **F-RECH-03** Related entries that can be enabled per collection: manual links first, then shared classifications, then similarity; pinning and exclusion by the editor.

### AI

- **F-IA-01** Model profiles configurable per task (writing, translation, vision, embeddings, classification, quality control, help).
- **F-IA-02** Every AI write creates a draft or a suggestion, with a diff to approve.
- **F-IA-03** MCP server exposing entries, schema, media and classifications with the token's permissions.
- **F-IA-04** Log of AI actions, monthly budget per site, marking of entries generated or modified by AI.
- **F-IA-05** No data sent to a provider not configured and accepted by the administrator.
- **F-IA-06** A single capability registry: each action of the core or of a module (create a draft, translate, classify a media item…) is declared once, typed by JSON Schema, with its permissions. It is automatically exposed to the MCP server, the ⌘K palette, agents and, if the theme allows it, through WebMCP.
- **F-IA-07** Site skills in Agent Skills format (SKILL.md): editorial guidelines, brand tone, SEO checklist, review procedure. Stored as versioned entries, editable in the admin, also provided by modules; applied by the internal assistant and exposed to external agents via MCP.
- **F-IA-08** Project templates ship an `AGENTS.md` and developer skills (create a module, a block, a theme, migrate from WordPress).
- **F-IA-09** Transparency (AI Act, article 50): the part generated or modified by AI is traced per entry and per block; the theme can display a notice; generated images carry a machine-readable mark (C2PA). Routine editorial assistance (proofreading, translation) is distinguished from generation.

### Site agents

- **F-AGENT-01** The administrator creates an agent from a template: role, skills, allowed capabilities, model profile, monthly budget.
- **F-AGENT-02** An agent acts with the permissions of a dedicated role, never more; it only accesses the collections and capabilities granted.
- **F-AGENT-03** Triggers: manual (hand an entry to the agent as to a colleague), on an event (moved to review, media import), on a schedule.
- **F-AGENT-04** Every result is a draft or a suggestion that lands in the "To rework" queue; no publishing without human approval.
- **F-AGENT-05** Each run is logged (inputs, steps, cost, result) and attributed to the agent and to the person who configured it; it can be replayed or undone.
- **F-AGENT-06** Templates provided in v1.0: reviewer (spelling, tone, SEO, accessibility), translator, media archivist (alt text, classification, credits), site watcher (broken links, outdated entries), linking (related entries).

### Contextual help

- **F-AIDE-01** Each screen, collection, field and action has a help key; four levels: hint, tooltip, panel, guided tour.
- **F-AIDE-02** Modules declare their help; the site administrator can override or enrich it.
- **F-AIDE-03** The help assistant answers from the help and the site's actual schema, citing the entry used.

### Users and functional security

- **F-USR-01** Customizable roles, permissions per collection, per field and per action.
- **F-USR-02** Sign-in by passkey, password + 2FA, or SSO (OIDC); re-authentication before sensitive actions.
- **F-USR-03** Viewable audit log: sign-ins, publishing, schema changes, AI actions.

### Multilingual and SEO

- **F-I18N-01** Locales per site; localizable or shared fields; AI-assisted translation as a draft.
- **F-SEO-01** Title and description per entry, canonical URL, sitemap, robots, structured data, `llms.txt`, Markdown version of pages, redirect management.
- **F-SEO-02** Reading by agents: each page is served as Markdown when the request asks for it (`Accept: text/markdown`); `llms.txt` and AI usage preferences (Content Signals in `robots.txt`) configurable in the admin.
- **F-SEO-03** Agents identified by Web Bot Auth are recognized; the administrator sets a policy per agent (allow, limit, block) and views agent traffic.

### Extensions

- **F-EXT-01** Extensions contribute collections, fields, blocks, hooks, scheduled tasks, routes, admin slots, help, AI tasks and MCP tools.
- **F-EXT-02** The administrator sees and accepts the capabilities requested by an extension before activation.
- **F-EXT-03** The developer overrides behavior without touching the core, through four typed mechanisms: events (react), filters (modify a value), interceptors (reject or wrap a sensitive operation), service replacement. A catalog of all extension points is generated and viewable in the technical admin.

### WordPress import

- **F-IMP-01** Import from the REST API or a WXR export: posts, pages, custom types, taxonomies, media, authors, ACF fields, redirects from old URLs.
- **F-IMP-02** Import report: items imported, skipped and to be reworked by hand (shortcodes, unknown blocks).

## Non-functional requirements

These thresholds are starting targets, to be confirmed during the POC; each is checked automatically by a harness gate.

| Requirement | Target | Measured by |
| --- | --- | --- |
| Cached public page response time | p95 < 50 ms server-side | Load test, production metrics |
| Uncached public page response time | p95 < 200 ms | Load test |
| Content API (read) | p95 < 100 ms for 50 entries | Load test |
| Public front end | "Good" Core Web Vitals: LCP < 2.5 s, INP < 200 ms, CLS < 0.1 | Lighthouse CI |
| Admin | Every action shows feedback in under 100 ms; edit screen loaded in under 1.5 s | Timed end-to-end tests |
| Capacity | 100,000 entries and 50,000 media items per site with no degradation beyond the targets | Load dataset |
| Footprint | Binary < 100 MB; idle memory < 150 MB | Build check |
| Security | Zero known critical or high vulnerabilities at release; OWASP ASVS level 2 targeted | Harness scans, external audit before v1.0 |
| Accessibility | Admin and reference theme compliant with RGAA 4 / WCAG 2.2 AA | Automated tests + manual audit |
| GDPR | Data hostable in Europe; no data sent to an AI provider without explicit configuration; export and deletion of personal data | Compliance review |
| Availability | 99.9% monthly for sites hosted by RuBee; zero-downtime deployments | Monitoring |
| Data | Daily backup, maximum loss 24 h (15 min with continuous archiving), restore tested every month | Automated restore drill |
| Compatibility | Minor version upgrade without intervention; reversible migrations | Migration tests |
| Admin browsers | Last two versions of Chrome, Firefox, Safari, Edge | End-to-end tests |

## Milestones to production

The schedule depends on available personal time; durations are estimates to be readjusted after the POC.

&#91;embedded content: milestones to production · 4 stages, 4 exit criteria\]

The POC validates the technical choices; the alpha delivers the MVP scope with the full harness; the beta puts the product to the test on three real sites; v1.0 is released only once all production release criteria are checked (Harness tab).

## Watch and outlook

December 2026 watch on how CMSs are evolving in response to agents. The points retained are integrated into the scope above; the watch is to be redone at each milestone.

| Trend | What others do | The CMS's response | Version |
| --- | --- | --- | --- |
| Agent Skills becomes a neutral standard (AAIF, Linux Foundation) | Contentful, DatoCMS, Contentstack and EmDash publish developer skills | Developer skills, then site skills for editors (differentiator) | MVP / v1.0 |
| Capability registry exposed to agents | WordPress 6.9: Abilities API + MCP adapter | Single capability registry (ADR 0014) | MVP |
| MCP 2026-07-28: stateless core, MCP Apps, tasks | Adopted by the main AI clients | Target this version; MCP Apps to approve drafts | MVP / v1.0 |
| Agents in the CMS | Sanity (Content Agent), Storyblok Agents, Cosmic | Bounded site agents: role, budget, mandatory draft | v1.0 |
| Sites readable and actionable by agents | Cloudflare (Markdown for agents), WebMCP in Chrome, NLWeb | Negotiated Markdown, llms.txt, theme WebMCP tools | MVP / v1.0 |
| Agent identification | Web Bot Auth (IETF) verified by Cloudflare, AWS, Akamai, Google | Policy and statistics per agent | v1.0 |
| AI transparency | AI Act art. 50 in force since August 2, 2026; C2PA adopted by Adobe, Google, OpenAI | AI traceability per entry, notice, C2PA | v1.0 |
| Agentic commerce | UCP (Google, Shopify), ACP (OpenAI, Stripe) | Dedicated module if there is demand | Later |
| Cooperation between agents | A2A v1.0, joined the AAIF | Agent card for the site's agents | Later |

## Risks, governance and structure

### Main risks

| Risk | Probability | Impact | Mitigation |
| --- | --- | --- | --- |
| Laravel Go in beta: APIs that change before 1.0 | High | Medium | Isolate the framework behind our interfaces; track releases; non-regression harness |
| Limited available time (personal project) | High | High | Strict MVP scope, agent-driven development, short milestones with exit criteria |
| Uneven quality of agent-produced code | Medium | High | Blocking harness, human review of sensitive zones, precise specifications |
| Security flaw at release | Medium | Very high | Harness security gates, external audit before v1.0, vulnerability disclosure program |
| Weak adoption against WordPress and EmDash | Medium | High | Careful WordPress import, pilot customers, MIT license, Laravel community |
| Dependence on an abandoned third-party building block (Huma, Tiptap) | Low | Medium | Building blocks isolated behind our interfaces; licenses that allow a fork |
| Ownership dispute with AmphiBee | Low | High | Strict separation of resources, written agreement with the associates, assignment to RuBee |
| Uncontrolled AI costs at customers | Medium | Medium | Budgets per site, economical models per task, cache |

### Governance

- **Backer and decision-maker**: Olivier, for RuBee.
- **Architecture decisions** recorded as ADRs in the repository (Technical tab).
- **Releases**: semantic versioning; one minor release per month after v1.0; security fixes within 72 h for critical flaws.
- **Community**: external contributions under a contributor license agreement (CLA), code of conduct, published security policy (`SECURITY.md`).

### License and structure

- **License**: core under MIT; premium modules under a RuBee commercial license; trademark registered in RuBee's name.
- **Building blocks**: only MIT-compatible licenses in the distributed product (MIT, Apache-2.0, BSD, MPL-2.0, PostgreSQL), checked automatically by the harness.
- **Structure**: RuBee, development on Olivier's personal time, without AmphiBee resources; written assignment of Olivier's rights to RuBee; written agreement with the AmphiBee associates. To be validated with the lawyer and the accountant.

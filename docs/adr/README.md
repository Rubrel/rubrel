# Architecture decision records (ADR)

Short MADR format: context, decision, consequences, status. A new decision takes the next free number (`NNNN-title.md`) and goes through Olivier's review (protected zone).

Numbers 0001 to 0017 follow the table in `docs/specs/Technical.md`; decisions from `docs/DECISIONS.md` missing from that table are numbered from 0018.

| No. | Decision | Status |
| --- | --- | --- |
| 0001 | [Laravel Go as the application foundation](0001-laravel-go-as-application-foundation.md) | Accepted |
| 0002 | [Single PostgreSQL: JSONB, full text and pgvector](0002-single-postgresql-jsonb-full-text-and-pgvector.md) | Accepted |
| 0003 | [Hybrid content schema, versioned in the database and exportable to files](0003-hybrid-content-schema-versioned-in-db-exportable-to-files.md) | Accepted |
| 0004 | [JSON Schema as the single source, validated by santhosh-tekuri/jsonschema](0004-json-schema-as-single-source-validated-by-jsonschema.md) | Accepted |
| 0005 | [Huma for the public API, isolated behind our layer](0005-huma-for-the-public-api-behind-our-layer.md) | Accepted |
| 0006 | [Plate for articles, Puck for pages](0006-plate-for-articles-puck-for-pages.md) | Superseded by 0037 |
| 0007 | [React SSR as the reference engine, templ as the second engine](0007-react-ssr-reference-engine-templ-second-engine.md) | Accepted |
| 0008 | [AI organized by tasks and profiles; AI writes as drafts](0008-ai-by-tasks-and-profiles-ai-writes-as-drafts.md) | Accepted |
| 0009 | [Extensions: Go modules, then WebAssembly plugins (wazero)](0009-extensions-go-modules-then-webassembly-plugins.md) | Accepted |
| 0010 | [MIT license for the core, compatible dependencies only](0010-mit-core-license-compatible-dependencies-only.md) | Accepted |
| 0011 | [API query grammar and error format](0011-api-query-grammar-and-error-format.md) | Accepted |
| 0012 | [Cache and invalidation strategy](0012-cache-and-invalidation-strategy.md) | Accepted |
| 0013 | [Permission and token model](0013-permission-and-token-model.md) | Accepted |
| 0014 | [Single capability registry](0014-single-capability-registry.md) | Accepted |
| 0015 | [Site skills in the Agent Skills format, stored as versioned entries](0015-site-skills-in-agent-skills-format-stored-as-entries.md) | Accepted |
| 0016 | [Site agents: dedicated role, mandatory draft, log](0016-site-agents-dedicated-role-mandatory-draft-log.md) | Accepted |
| 0017 | [Typed extension points: events, filters, interceptors and service container](0017-typed-extension-points.md) | Accepted |
| 0018 | [Valkey for cache and queues](0018-valkey-for-cache-and-queues.md) | Accepted |
| 0019 | [Six-point field type contract](0019-six-point-field-type-contract.md) | Accepted |
| 0020 | [MCP: official Go SDK, 2026-07-28 specification](0020-mcp-official-go-sdk-specification-2026-07-28.md) | Accepted |
| 0021 | [AGENTS.md and skills for developers](0021-agents-md-and-skills-for-developers.md) | Accepted |
| 0022 | [Agent reading: negotiated Markdown, llms.txt, Content Signals, WebMCP](0022-agent-reading-negotiated-markdown-llms-txt-webmcp.md) | Accepted |
| 0023 | [Agent traffic: Web Bot Auth and per-agent policy](0023-agent-traffic-web-bot-auth-and-per-agent-policy.md) | Accepted |
| 0024 | [AI Act art. 50: AI traceability per entry and per block](0024-ai-act-art-50-ai-traceability-per-entry-and-block.md) | Accepted |
| 0025 | [Deferred until after v1.0: multi-step agents, A2A, agentic commerce](0025-deferred-after-v1-0-multi-step-agents-a2a-agentic-commerce.md) | Accepted |
| 0026 | [Media: imgproxy, tusd and Uppy](0026-media-imgproxy-tusd-and-uppy.md) | Accepted |
| 0027 | [Search: PostgreSQL and pgvector, Bleve or Meilisearch CE](0027-search-postgresql-and-pgvector-bleve-or-meilisearch-ce.md) | Accepted |
| 0028 | [Admin: React, Inertia, shadcn/ui, Lucide icons](0028-admin-react-inertia-shadcn-ui-lucide-icons.md) | Accepted |
| 0029 | [Guided tours: driver.js](0029-guided-tours-driver-js.md) | Accepted |
| 0030 | [Rubrel brand: paper and ink](0030-rubrel-brand-paper-and-ink.md) | Accepted |
| 0031 | [v1 interface options](0031-v1-interface-options.md) | Accepted |
| 0032 | [Lettrine logo](0032-lettrine-logo.md) | Accepted, to be redrawn (see 0035) |
| 0033 | [Project backer: RuBee](0033-project-backer-rubee.md) | Accepted |
| 0034 | [Product name: Lettrine](0034-product-name-lettrine.md) | Superseded by 0035 |
| 0035 | [Product name: Rubrel](0035-product-name-rubrel.md) | Accepted |
| 0036 | [English as the repository language](0036-english-as-the-repository-language.md) | Accepted |
| 0037 | [One block editor for all content](0037-one-block-editor-for-all-content.md) | Accepted |
| 0038 | [Rendering interface: pure engines over a resolved view](0038-rendering-interface-pure-engines-over-a-resolved-view.md) | Proposed |
| 0039 | [React SSR in a supervised Node process, over stdio](0039-react-ssr-in-a-supervised-node-process-over-stdio.md) | Proposed |
| 0040 | [Inline block props, plain or rich, and editable regions](0040-inline-block-props-and-editable-regions.md) | Proposed |
| 0041 | [Theme blocks in the canvas, device preview in a sandboxed iframe](0041-theme-blocks-in-the-canvas-device-preview-in-a-sandboxed-iframe.md) | Proposed |
| 0042 | [Block styles: supports, theme presets, guarded custom values, responsive values](0042-block-styles-presets-custom-values-responsive.md) | Proposed |
| 0043 | [Theme style configuration file and breakpoints](0043-theme-style-configuration-and-breakpoints.md) | Proposed |
| 0044 | [Publication workflow: a working copy, a published copy and revisions](0044-publication-workflow-working-and-published-copies.md) | Proposed |
| 0045 | [MCP server: surface, permissions and limits](0045-mcp-server-surface.md) | Proposed |
| 0046 | [Admin sign-in with a token-backed session, and how the admin is built](0046-admin-sessions-and-admin-app.md) | Proposed |
| 0047 | [A theme declares the stylesheets and fonts of its pages](0047-theme-stylesheets-and-fonts.md) | Proposed |
| 0048 | [Editor panels: block icons from the schema, shared list, controls of the inspector](0048-editor-panels-icons-and-controls.md) | Proposed |
| 0049 | [Media library: uploads, renditions and serving](0049-media-library-uploads-renditions-and-serving.md) | Proposed |
| 0050 | [Content model compiled into the schema, and guarded schema changes](0050-content-model-compiled-into-the-schema.md) | Proposed |
| 0051 | [The public site for search engines and agents](0051-public-site-for-search-engines-and-agents.md) | Proposed |
| 0052 | [Administration of accounts, re-authentication and the audit log viewer](0052-accounts-audit-and-reauthentication.md) | Proposed |
| 0053 | [Default grants, media fields and who sees a collection](0053-default-grants-media-fields-and-who-sees-a-collection.md) | Proposed |
| 0054 | [Uploaded images are decoded before they are accepted](0054-uploads-are-decoded-before-they-are-accepted.md) | Proposed |
| 0055 | [Global content and menus are collections holding one entry per locale](0055-global-content-and-menus-as-collections.md) | Proposed |
| 0056 | [Command palette, global keys and screen help](0056-command-palette-global-keys-and-screen-help.md) | Proposed |
| 0058 | [Memory limit of the server and budget of the page cache](0058-server-memory-limit-and-page-cache-budget.md) | Proposed |
| 0059 | [Adopt Laravel Go now, on its 0.x releases](0059-adopt-laravel-go-now.md) | Accepted |
| 0060 | [Admin design language: one coherent finish on the existing tokens](0060-admin-design-language.md) | Superseded by 0086 |
| 0074 | [Media library and classifications for MCP and agents](0074-media-and-classifications-for-mcp-and-agents.md) | Proposed |
| 0075 | [Harness gates: contract, browsers and looks, nightly](0075-harness-gates-contract-browsers-nightly.md) | Proposed |
| 0076 | [Site search on PostgreSQL full text, with a vector hook that is off by default](0076-site-search-on-postgresql-full-text-with-a-disabled-vector-hook.md) | Proposed |
| 0077 | [Signed webhooks and the outgoing request guard](0077-signed-webhooks-and-the-outgoing-request-guard.md) | Proposed |
| 0078 | [Indexed fields, manual and tree order, include and duplicate files](0078-indexed-fields-manual-and-tree-order-include-and-duplicates.md) | Proposed |
| 0079 | [Contextual help served by the server, overridden by the site, with a guided tour](0079-contextual-help-served-overridden-by-the-site-with-a-guided-tour.md) | Proposed |
| 0080 | [Entry templates, block locks and soft locking](0080-entry-templates-block-locks-and-soft-locking.md) | Proposed |
| 0082 | [Terms, term pages and the ordering screen](0082-terms-term-pages-and-the-ordering-screen.md) | Proposed |
| 0084 | [WordPress import from a WXR file or the REST API, as drafts, with a report](0084-wordpress-import.md) | Proposed |
| 0085 | [Web Bot Auth: agent recognition, per-agent policy and traffic counts](0085-web-bot-auth-agent-recognition-policy-and-traffic-counts.md) | Proposed |
| 0086 | [Admin interface on shadcn/ui, built on Base UI](0086-admin-interface-on-shadcn-ui.md) | Proposed |
| 0087 | [Traces are exported to the operator's collector, through the outgoing guard and filtered](0087-traces-exported-to-the-operators-collector.md) | Proposed |
| 0088 | [Events are delivered by a dispatcher of our own, after the pgx commit](0088-events-on-a-dispatcher-of-our-own-after-the-commit.md) | Proposed |
| 0089 | [Time savers of the admin: list actions, views, toasts](0089-admin-list-actions-and-time-savers.md) | Proposed |
| 0090 | [Media libraries, smart collections, near-duplicates and rights alerts](0090-media-libraries-smart-collections-near-duplicates-and-rights-alerts.md) | Proposed |
| 0091 | [Multilingual content: locales, translation groups, shared fields and URLs](0091-multilingual-content-locales-translation-groups-and-urls.md) | Proposed |
| 0093 | [Related entries: pins, shared terms, and a place for likeness](0093-related-entries-pins-shared-terms-and-a-place-for-likeness.md) | Proposed |
| 0094 | [Schema files: export and import](0094-schema-files-export-and-import.md) | Proposed |
| 0095 | [TypeScript client generated from the OpenAPI document](0095-typescript-client-generated-from-openapi.md) | Proposed |
| 0096 | [A second factor with authenticator apps, and who needs one](0096-second-factor-with-authenticator-apps.md) | Proposed |
| 0097 | [Passwords and single sign-on, off by default](0097-passwords-and-single-sign-on.md) | Proposed |
| 0098 | [AI layer: providers, keys, tasks, jobs and budgets](0098-ai-providers-keys-tasks-jobs-and-budgets.md) | Proposed |
| 0099 | [AI: consent, privacy and marks of what AI produced](0099-ai-consent-privacy-and-marks.md) | Proposed |
| 0100 | [Compiled modules: manifest, acceptance and guarded extension points](0100-compiled-modules-manifest-acceptance-and-guarded-extension-points.md) | Proposed |
| 0103 | [The admin in French, translations out of date, and a language switcher in themes](0103-admin-in-french-outdated-translations-and-language-switcher.md) | Proposed |
| 0104 | [View types from Go, no approval in an MCP App, WebMCP when it ships](0104-view-types-mcp-apps-and-webmcp.md) | Proposed |

## Mapping to `docs/DECISIONS.md`

Each row of `DECISIONS.md` is covered by exactly one ADR. ADR 0036 comes from an owner decision, not from a row of `DECISIONS.md`. ADRs 0038 to 0041 implement ADR 0007 (`Editing and rendering › Site rendering`) and come from the rendering plan in `docs/specs/Rendering.md`, not from rows of their own.

| DECISIONS.md row | ADR |
| --- | --- |
| Foundation › Language and framework | [0001](0001-laravel-go-as-application-foundation.md) |
| Foundation › Database | [0002](0002-single-postgresql-jsonb-full-text-and-pgvector.md) |
| Foundation › Content model | [0003](0003-hybrid-content-schema-versioned-in-db-exportable-to-files.md) |
| API and AI › Validation | [0004](0004-json-schema-as-single-source-validated-by-jsonschema.md) |
| API and AI › Public API | [0005](0005-huma-for-the-public-api-behind-our-layer.md) |
| Editing and rendering › Content editor | [0037](0037-one-block-editor-for-all-content.md) (supersedes [0006](0006-plate-for-articles-puck-for-pages.md)) |
| Editing and rendering › Site rendering | [0007](0007-react-ssr-reference-engine-templ-second-engine.md) |
| API and AI › AI | [0008](0008-ai-by-tasks-and-profiles-ai-writes-as-drafts.md) |
| Editing and rendering › Extensions | [0009](0009-extensions-go-modules-then-webassembly-plugins.md) |
| Structure › License | [0010](0010-mit-core-license-compatible-dependencies-only.md) |
| Capabilities, skills and agents › Capability registry | [0014](0014-single-capability-registry.md) |
| Capabilities, skills and agents › Site skills | [0015](0015-site-skills-in-agent-skills-format-stored-as-entries.md) |
| Capabilities, skills and agents › Site agents | [0016](0016-site-agents-dedicated-role-mandatory-draft-log.md) |
| Foundation › Cache and queues | [0018](0018-valkey-for-cache-and-queues.md) |
| Foundation › Field contract | [0019](0019-six-point-field-type-contract.md) |
| API and AI › MCP | [0020](0020-mcp-official-go-sdk-specification-2026-07-28.md) |
| Capabilities, skills and agents › MCP | [0020](0020-mcp-official-go-sdk-specification-2026-07-28.md) |
| Capabilities, skills and agents › Developer skills | [0021](0021-agents-md-and-skills-for-developers.md) |
| Capabilities, skills and agents › Agent reading | [0022](0022-agent-reading-negotiated-markdown-llms-txt-webmcp.md) |
| Capabilities, skills and agents › Agent traffic | [0023](0023-agent-traffic-web-bot-auth-and-per-agent-policy.md) |
| Capabilities, skills and agents › AI Act art. 50 | [0024](0024-ai-act-art-50-ai-traceability-per-entry-and-block.md) |
| Capabilities, skills and agents › Later | [0025](0025-deferred-after-v1-0-multi-step-agents-a2a-agentic-commerce.md) |
| Editing and rendering › Media | [0026](0026-media-imgproxy-tusd-and-uppy.md) |
| Editing and rendering › Search | [0027](0027-search-postgresql-and-pgvector-bleve-or-meilisearch-ce.md) |
| Admin interface › Foundation | [0028](0028-admin-react-inertia-shadcn-ui-lucide-icons.md) |
| Admin interface › Guided tours | [0029](0029-guided-tours-driver-js.md) |
| Admin interface › Contextual help | [0079](0079-contextual-help-served-overridden-by-the-site-with-a-guided-tour.md) |
| Admin interface › Brand | [0030](0030-rubrel-brand-paper-and-ink.md) |
| Admin interface › v1 options | [0031](0031-v1-interface-options.md) |
| Admin interface › Logo | [0032](0032-lettrine-logo.md) |
| Admin interface › Editor panels | [0048](0048-editor-panels-icons-and-controls.md) |
| Admin interface › Design language | [0086](0086-admin-interface-on-shadcn-ui.md) (supersedes [0060](0060-admin-design-language.md)) |
| Content › Indexed fields, order, include, duplicates | [0078](0078-indexed-fields-manual-and-tree-order-include-and-duplicates.md) |
| Editing › Templates, block locks, soft locking | [0080](0080-entry-templates-block-locks-and-soft-locking.md) |
| Content › Terms, term pages, ordering screen | [0082](0082-terms-term-pages-and-the-ordering-screen.md) |
| Foundation › Production wiring | [0083](0083-production-wiring-valkey-object-storage-proxies-and-the-image.md) |
| Content › WordPress import | [0084](0084-wordpress-import.md) |
| Foundation › Personal data, backups, metrics, memory | [0101](0101-personal-data-backups-metrics-and-memory.md) |
| Media › Libraries, smart collections, rights | [0090](0090-media-libraries-smart-collections-near-duplicates-and-rights-alerts.md) |
| Editing › Players, embeds, content security policy | [0102](0102-players-embeds-and-the-content-security-policy.md) |
| Content › Global content and menus | [0055](0055-global-content-and-menus-as-collections.md) |
| Structure › Backer | [0033](0033-project-backer-rubee.md) |
| Structure › Name | [0035](0035-product-name-rubrel.md) (supersedes [0034](0034-product-name-lettrine.md)) |

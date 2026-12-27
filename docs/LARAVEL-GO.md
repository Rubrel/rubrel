# Moving Rubrel onto Laravel Go

Status: working document for ADR [0059](adr/0059-adopt-laravel-go-now.md). Owner decision of 2026-12-16: Rubrel moves onto Laravel Go **now**, on its current 0.x release, and follows later releases with the framework's upgrade guide and AI skills. Step 1 (application, configuration, routing, middleware, lifecycle) is built in `core/foundation`, and lanes 2 (commands), 3 (traces) and 4 (events) are done. Lanes 5 (cache, limits), 6 (migrations) and 7 (queues) were studied on 2026-12-27 and stay Rubrel's at v0.3.0 ([ADR 0092](adr/0092-limits-migrations-and-webhook-queue-stay-rubrels-on-laravel-go-0-3.md)); section 3 plans the rest.

## Can the router take plain `net/http` handlers?

**Yes.** `routing.Router.Handle(pattern, http.Handler)` mounts a standard handler: the body is left unread, no input is parsed, and the handler writes to the response itself. Huma, MCP, tus and the render handlers stay exactly as they are, on top of the framework's router. Built and tested in step 1.

Four limits, found in the code of v0.3.0 and bridged in `core/foundation`:

1. **The framework's middleware cannot wrap a standard handler.** The handler writes after the middleware has returned, so `web.Middleware` (and `web.WrapMiddleware` around a `func(http.Handler) http.Handler`) sees neither its status nor its body, nor a panic of it. Native middleware can set headers beforehand, which is how the security headers are set. The access log and panic recovery wrap the whole application instead.
2. **The kernel rewrites the request before routing**: it trims a trailing slash, deletes `X-Forwarded-*` from peers it does not trust, wraps the body in a 2 MiB limit (16 MiB for uploads), and its router redirects or refuses unclean paths. The router therefore reads a copy of the request, and each handler receives the request as the server read it.
3. **Every route has a 30 s timeout by default.** The routes of step 1 set none; the server's own timeouts apply.
4. **The framework adds routes of its own.** By default it serves two local folders under `/storage` (`GET` and `PUT`), more specific than the site's catch-all. They are unmounted, and a test holds the router to the routes Rubrel gives it.

## What was read, and how far to trust it

| Source | What it is | Used for |
| --- | --- | --- |
| Go module proxy, `go.laravel.com` | `@latest` is **v0.3.0**, published 2026-12-08T19:37Z, commit `dd3169b0f6b76af4b5de96b4a7ca2f7c3ba928a8`. Earlier tags: v0.1.0, v0.1.1, v0.1.2, v0.2.0. Still the latest on 2026-12-16. | The version in `go.mod`. |
| Source of tag v0.3.0 (`github.com/laravel/go-framework`, `LICENSE.md`: MIT, Laravel Holdings Inc.) | Code and the `docs/*.md` bundled in the module | Every API name below was checked here, or is marked otherwise. |
| `github.com/laravel/go-framework`, branch of development, 2026-12-16 | Unreleased commits (unique jobs, transaction observers, finish callbacks) and a `CHANGELOG.md` that v0.3.0 does not ship | What the next upgrade brings. Already announced: `web.Request.OnFinish` becomes `AfterResponse` (Rubrel uses neither). |
| `github.com/laravel/go`, branch `0.x` | The starter application (`bootstrap/app.go`, `routes/`, `database/`, `handlers/`) and its `.agents/skills/`, among them `upgrading-laravel-go` | Conventions and the upgrade procedure |

Rules for this document: nothing is invented; "unverified" says which source would settle it; paths are relative to the module root (`go.laravel.com@v0.3.0/`). What step 1 built is tested; every other line is a reading of documentation and code, not a measurement.

The framework itself says it is in beta: "Releases before 1.0 may include breaking changes to APIs and configuration" (`docs/upgrading.md`, `docs/installation.md`). It requires Go 1.27 (`go.mod`), which is what Rubrel's `go.mod` already declares. No stable tag exists yet. The owner's expectation is a stable release around January 2027; no source read here confirms a date. Rubrel does not wait for it.

## 1. What Rubrel implements today, and where Laravel Go fits

Status: **available** (exists at v0.3.0 and does what Rubrel needs), **partial** (exists, but with a gap named in the row), **missing** (no first-party equivalent), **unverified** (needs the source named in the row).

"Moves" is what Rubrel code would stop owning. "Stays" is what remains ours, because of an ADR or a Rubrel rule.

| Concern | Rubrel today | Laravel Go v0.3.0 | Status | What moves | What stays | Risk |
| --- | --- | --- | --- | --- | --- | --- |
| HTTP routing and middleware | **On Laravel Go** (step 1): `core/foundation`, `core/server/routes.go` | `routing.Router`; `route.Handle` mounts a standard handler (`routing/router.go`, `docs/handlers.md`) | available, with the limits above | The mux that picks the area, the security headers | The handlers, the authentication chain inside the API area, access log, recovery, request ID. None of the default global middleware: they trim and rewrite input, spoof methods, check the host against `APP_URL` and set their own headers | An upgrade that adds a default middleware or a kernel rewrite: the tests of `core/server/routes_test.go` compare what each handler receives with what was sent |
| Request validation | JSON Schema, one source (ADR 0004, AGENTS.md rule 1), `core/validation` over santhosh-tekuri/jsonschema | Validation is per Go struct: a `Rules()` method with `validation.For` and `rule.Field` (`docs/validation.md`). No JSON Schema support found in `docs/` | missing for our purpose | Validation of framework-owned inputs only (login forms, if Laravel's login handler is ever used) | Everything content-related. Using struct rules for content would duplicate each rule by hand and break rule 1 | None if we keep it out; high if it creeps in. It must stay out of the content path |
| OpenAPI generation | Huma generates OpenAPI 3.1; `api/openapi.json`; oasdiff gate (ADR 0005) | No first-party generator: a search of the v0.3.0 source for "openapi" returns nothing. A third-party package exists (`github.com/emmajiugo/laravel-go-openapi`, built against v0.2.0 per its README); not reviewed | missing | Nothing | Huma and `core/api/humaapi` entirely | Low. Huma is mounted with `route.Handle`. Open question 8 |
| Authentication, sessions, tokens | `core/auth`: tokens with kinds, restrictions, IP and expiry (`token.go`), sessions in PostgreSQL (`session.go`), passkeys (`passkeys/`), CSRF through `http.CrossOriginProtection` (`accountshttp`) | Session auth with one user type: `auth.Session[U]`, `auth.Authenticatable` (`AuthIdentifier`, `AuthPassword`, `AuthRememberToken`), bcrypt, remember cookie, throttling (`docs/authentication.md`). Session drivers: cookie, database, redis, file, memory; `session.Store` is a three-method interface for our own (`session/store.go`). Stateless requests: a request guard through `auth.Via[U](func(*web.Request) (*U, error))` (`auth/middleware.go`). No bearer-token model, no scopes, no passkeys found | partial | The session cookie, CSRF token, login throttling and the remember cookie, if the admin sign-in is moved | Token kinds and restrictions (ADR 0013), the permission model, passkeys, account administration (ADR 0052), the audit events. They plug in through `auth.Via` and a `session.Store` backed by our tables | Sensitive zone (AGENTS.md): human review. `auth.Session` serves **one** user type, and `Authenticatable` wants bcrypt hashes: Rubrel's sign-in is by token secret and passkey, not password (ADR 0046). Whether the framework can run with no password at all is unverified; source needed: `auth/` tests for a user with an empty `AuthPassword`, or the authors' answer (question 6) |
| Authorization | `capability.Authorizer` and the single capability registry (ADR 0013, 0014, `core/capability`, `core/permission`) | `auth.Ability[U]` policy functions, `auth.Authorize`, `auth.Can`, `auth.AuthorizeFor` (`docs/authorization.md`) | partial | Nothing by default | The registry stays the only source of what an actor may do (ADR 0014). A Laravel `Ability` may wrap `Authorizer` where the framework needs a decision; it never holds a rule | Two sources of truth if abilities hold rules. Keep abilities as one-line calls into the registry |
| Database access | `pgxpool` behind adapters, depguard confines `pgx` to `core/database` and the three `postgres` packages (ADR 0002) | `database/sql` with its own drivers, PostgreSQL via `pgx/v5` (`go.mod`); `db.Select`, `db.Exec`, transactions through `ctx`; models and a query builder; `db.From(ctx).Pool()` returns the `*sql.DB` (`db/db.go`); JSON columns, a `db.Vector` type, `table.Vector` and `schema.EnsureVectorExtension` for pgvector (`docs/queries.md`, `docs/search.md`, `docs/models.md`) | partial | Pool ownership and transactions, in the last step only | Our SQL and the adapters. The models and query builder are not adopted for content (typed JSONB queries, ADR 0002, 0003): the adapters keep their SQL | Two pools (pgxpool and `database/sql`) during the transition, doubling connections. Transactions that must span an adapter call and a framework call (events after commit, jobs after commit) need one shared transaction: unverified how to give the framework an existing `pgx.Tx`; source needed: `db/` package, or the authors (question 3) |
| Migrations | Embedded `.up.sql` and `.down.sql` files, one `rubrel_migrations` table, an advisory lock, all pending run in one transaction (`core/database/migrate.go`) | Go functions listed in `migrations.All`, run in name order, recorded in a `migrations` table, **forward-only: no `down`** (`docs/migrations.md`); `db.Exec` runs raw SQL, so `.sql` files can be embedded and executed; a database lock stops two servers migrating at once; `NoTransaction` per migration; package migrations (`app.Migrations`); a schema dump | partial | The runner and the history table | The SQL files. A Laravel migration is a one-line wrapper that executes an embedded file | Our `down` files and the "rollback in one command" line of `Technical.md` (Infrastructure) have no equivalent: owner decision (question O1). The history needs a one-time bridge (copy `rubrel_migrations` rows into `migrations`). The table name is not configurable as far as read: unverified, authors' question 7 |
| Queues | Webhook deliveries only, in PostgreSQL (`core/webhooks`, ADR 0077). ADR 0018 chose Valkey; `Technical.md` sends renditions, AI calls and webhooks through queues | `queue.Dispatch`, jobs with `Handle(ctx) error`, retries, backoff, chains, batches, job middleware, failed jobs; drivers database, Redis, SQS, and a driver interface (`docs/queues.md`, `queue/redisqueue`); Redis driver works with Valkey (`docs/cache.md`, `docs/redis.md`) | available | New kinds of jobs | Webhook deliveries (ADR 0092); job payloads and what jobs do | Valkey compatibility is stated for cache and sessions in the docs; for the queue driver, source needed: `queue/redisqueue` tests against Valkey. AI-budget and audit rules (ADR 0008, 0024) must be enforced inside jobs, not assumed |
| Scheduled tasks | **On Laravel Go** (step 1): a `laravel.Tick` every 10 s that calls `content.Service.PublishDue` | `laravel.Tick{Name, Every, Run, When, RunOnShutdown}` for in-process repeating work (`ticks.go`); `schedule.Schedule` with cron-style frequencies, `OnOneRunner`, `WithoutOverlapping`, run by `schedule:run` from cron (`docs/scheduling.md`) | available | The ticker and its start/stop code | The function that applies due publications | The scheduler is minute-based; the 10-second cadence is a `Tick`. Ticks run per process: with several instances, publication must stay idempotent or use a lock (`cache.Lock`) |
| Events and hooks | **Events on Laravel Go** (lane 4): `core/events`, `core/foundation`. ADR 0017's filters, interceptors and service container are not built | `event.Listen`, `ListenAtDispatch`, `ListenQueued`, and `Listener.ContinueOnError` (`event/event.go`, `docs/events.md`); delivery waits for the commit. **No filters or interceptors** (nothing found) | partial | Events (ADR 0017 already says so) | Filters, interceptors and the service container: our own, behind our interface | ADR 0017's text matches v0.3.0. Event payloads are our types; `laravel.Package` and `Registrar` carry module registration (`package.go`) |
| Cache | Page cache with a tag per object read, invalidated on publish (ADR 0012, `core/render/pagecache`) | `cache.Remember`, locks, counters, stores memory, database, Redis (also Valkey), failover, our own through `cache.Store` (`cache/cache.go`). **No tags** | partial | Key/value cache, locks and rate-limit counters | Tag invalidation and the page cache (ADR 0012). A `cache.Store` can sit under them as the byte store | Tag semantics must not be re-created inside the framework's cache |
| Mail | None | Mailables, transports Resend, SES, log, failover, our own through a transport interface (`docs/mail.md`, `mail/`). **No SMTP** (a search of the source finds none) | partial | New feature; written on the framework | A custom transport if SMTP is required | Hosts that only offer SMTP need our transport. Authors' question 4 |
| Storage | `core/media`: S3 storage, tusd uploads, imgproxy (ADR 0026, 0049) | `storage` disks: local, public, S3 and S3-compatible with `AWS_ENDPOINT`, path-style option, temporary URLs and temporary upload URLs, read-through disks (`docs/filesystem.md`) | partial | Only simple file storage for new features | tusd, imgproxy, decoding and renditions (ADR 0026, 0054) | Cellar compatibility is plausible (S3-compatible endpoint) but unverified: source needed, a test against Cellar |
| Configuration | `RUBREL_*` read in `cmd/rubrel`; the framework is given a closed set of its own values (`core/foundation`), and takes no configuration from the process environment or a dotenv file (it still reads `TERM`, `NO_COLOR` and `TRACEPARENT` itself) | `.env` plus real environment, typed `config.Config`, `env.String/Int/Bool/List/Require`, validation at start, `Configure` hook, own settings in `services.New` (`docs/configuration.md`) | available | `.env` loading and the typed config | Variable names (`RUBREL_*`), kept stable for operators | Operators' variables must not be renamed. `APP_ENV` defaults to `production`, `APP_KEY` is required for cookies |
| CLI commands | **On Laravel Go** (lane 2) but for `serve`'s command line: `cmd/rubrel/cli.go` | `laravel.Command` (`Name`, `Description`, `Flags`, `Run(ctx, *console.Console)`), registered in `Options.Commands`; the binary runs `./app <command>`; built-in `migrate`, `queue:work`, `schedule:run` (`docs/console.md`) | available | Argument parsing and the `serve` entry | `admin` must keep printing the token on stdout alone (scripts capture it); `go:generate` of `openapi` | `serve` becomes the framework's `serve`: signal handling and graceful shutdown (`SERVER_SHUTDOWN_TIMEOUT`) must be re-tested |
| Testing | `go test`, Postgres test database (`RUBREL_TEST_DATABASE_URL`, `core/database/databasetest`), coverage ratchet | `laraveltest.New`, `RefreshDatabase`, fakes for mail, queue, events, storage, time travel (`docs/testing.md`) | available | Nothing in the current suites | All current tests. New code may use the fakes | The "no loss of tests" condition (ADR 0059): the test count and coverage may only go up |
| Logging | `log/slog`, depguard bans `log`; traces **on Laravel Go** (lane 3, ADR 0087) | `log/slog` is the logger; request id, job and command tags; `LogHandler` option; OpenTelemetry tracing from an OTLP endpoint (`docs/logging.md`, `docs/tracing.md`) | available | Log setup, request id, tracing (Technical.md asks for OpenTelemetry) | Our personal-data filtering in log handlers | `LOG_*` variables replace ours; `Logger` option keeps a logger of our own |
| Health | Not implemented as `/health` and `/ready` (Technical.md, Observability) | `/up`, configurable path, answered before middleware (`docs/routing.md`) | partial | `/up` | `/ready` (database and Valkey check) stays ours, mounted as a route | Naming: `/health` requested in Technical.md, `/up` is the default; set `Routes.Health` |
| Admin pages | A single-page application on the public API (ADR 0046) | Inertia with React, Vite, SSR (`docs/inertia.md`). ADR 0028 chose Inertia | unverified | Possibly the admin shell | The editor and all admin code | ADR 0046 built the admin as an API client, not Inertia pages. Whether to serve it through Inertia is open (question O2). Source needed: `docs/inertia.md` read against the admin's shape |

### Not mapped, because Rubrel does not implement it yet

Durable workflows (site agents, ADR 0016: `workflow` package, five tables, `docs/workflows.md`), real time (Reverb, `docs/broadcasting.md`), notifications, rate limiting (`docs/rate-limiting.md`, ours is `core/ratelimit`: see lane 5), feature flags, search (`docs/search.md`, has database full text and pgvector engines; ADR 0027 decides what Rubrel uses). Read them when the feature is built; none of them blocks the first steps below.

## 2. What must stay independent

The framework is the foundation, not the model. Three boundaries keep it replaceable and keep the product's own rules in one place.

**The rendering interface (ADR 0038).** `render.Engine` takes a `context.Context` and a resolved `View` and returns a `Page`. It never sees `*web.Request`, a session, a route or the database. The view builder and the page cache sit in Go above it. The framework therefore touches rendering at one point only: the route that calls the view builder and writes the `Page`. Everything under `core/render` (`react`, `templengine`, `markdown`, `pagecache`) keeps its imports as they are, and no `go.laravel.com` package is allowed there.

**The `core/` boundaries.** `core/content`, `core/capability`, `core/permission`, `core/media`, `core/auth` and the rest are services over interfaces. The framework appears in two places only:

1. `core/foundation`, which builds the `laravel.App` from `laravel.Options` and exposes Rubrel's own types (`Route`, `Tick`, later queues, events, mail);
2. `core/server`, which declares the routes, and `cmd/rubrel`, which declares the ticks, in those types.

Handlers keep the signature `http.Handler` (Huma, MCP, render, tus). Services keep taking `context.Context` and plain types, never `*web.Request`.

**The depguard rule** (`harness/golangci.yml`, `laravel-adapter`) denies `go.laravel.com` everywhere but `core/foundation`. It is tighter than first planned: `cmd/rubrel` does not import the framework either. The existing rules stay: `pgx` behind `core/database` and the postgres adapters, Huma behind `core/api/humaapi` (ADR 0005), tusd behind `core/media/tus`, `jsonschema` behind `core/validation`.

How it sits: `laravel.New(Options)` returns an `*App` that is an `http.Handler`. Its routes mount our handlers with `route.Handle`. The framework owns the outer edge (process, config, logs, CLI, workers, ticks) and our services stay inside it.

## 3. Migration plan

Every lane is one pull request that can be reverted alone. None weakens a gate: the test count and the coverage ratchet only go up, the OpenAPI document does not change, the authorization matrix and the `down` migrations stay. A layer that cannot move without losing a guarantee keeps its bridge.

### Step 1, done: the application

| Part | On the framework | Bridge, and why |
| --- | --- | --- |
| Application and configuration | `laravel.New(laravel.Options{…})` in `core/foundation` | `Options.Env` is a closed set of values; `laravel.Run` and `App.Run` are not used (they copy a dotenv file into the process) |
| Routing | One route per area in `routes.Bare` | The router reads a copy of the request (kernel rewrites, above) |
| Middleware | Native global middleware for the security headers | Access log, recovery and request ID wrap the application: framework middleware cannot see a standard handler's response |
| Lifecycle | `rubrel serve` runs as a long-running `laravel.Command` with ticks; the scheduler is a `laravel.Tick` | **The HTTP server stays ours** (`server.Serve`): `App.Serve` has no read or write timeout and no drain delay (`serve.go`) |
| Logging | The framework logs through Rubrel's `slog` handler, without its debug records (its request log names preview tokens) | Rubrel's `RUBREL_LOG_*` stay |
| Health | `GET /health` and `GET /ready` are routes | `Routes.Health` is left empty: it answers an HTML page, and only one path |

### Lanes 2 and 3, done: commands and traces

| Part | On the framework | Bridge, and why |
| --- | --- | --- |
| Commands | `admin`, `recover`, `openapi`, `check`, `health` run as `laravel.Command`s (`foundation.Execute`) | **Rubrel reads the command line** (`cmd/rubrel/cli.go`) and gives the framework the name alone: no `-q`, `-v`, `-n`, no help of the framework's, no built-in command. A command's error is kept from the framework, which would log it a second time |
| Traces | The framework's request and tick spans, exported when `RUBREL_TRACING_ENDPOINT` is set ([ADR 0087](adr/0087-traces-exported-to-the-operators-collector.md)) | **The tracer is ours**: the framework's exporter has its own HTTP client and records paths. Spans leave through `core/outbound` and an allow list |
| Request ID | Given to the framework | Still generated by Rubrel: it is needed outside the application (access log, audit) |

`/metrics` is not built.

### Remaining lanes

Order: the lanes without a schema change first; 4 is independent.

| Lane | What moves | What Laravel Go lacks at v0.3.0, and the bridge | Guarantee to prove before merge | Size, review |
| --- | --- | --- | --- | --- |
| **4. Events**, done ([ADR 0088](adr/0088-events-on-a-dispatcher-of-our-own-after-the-commit.md)) | ADR 0017's typed events on `event.Listen`; `content.Change` (cache purge, search, webhooks) becomes listeners | No filters or interceptors: ours, behind the same interface. Events dispatched from pgx transactions do not wait for their commit: dispatch after the commit, as `WithOnChange` does now | A refused or rolled-back write purges nothing and sends nothing | M, yes (publishing) |
| **5. Cache store, locks, rate limits**, studied, not moved ([ADR 0092](adr/0092-limits-migrations-and-webhook-queue-stay-rubrels-on-laravel-go-0-3.md)) | Nothing at v0.3.0 | `cache.MemoryStore` is not bounded (250 MB for a million addresses). `rate` has no doubling lockout, gives back no single attempt and reads the instance's clock. `cache.Lock` ends after a delay, unlike the PostgreSQL locks in use. The Redis client has no Sentinel. No cache tags | `ratelimit_test.go` and `shared_test.go` unchanged | Look again when the store is bounded and the client knows Sentinel |
| **6. Database and migrations**, studied, not moved ([ADR 0092](adr/0092-limits-migrations-and-webhook-queue-stay-rubrels-on-laravel-go-0-3.md)) | Nothing at v0.3.0 | One transaction per migration, and none around them all: a failed upgrade stops half-way. The history table and the lock are fixed and differ from ours, so an old and a new version starting together would not wait for each other. **No `down`**. A second pool | `core/database/upgrade_test.go`: a database at any earlier version upgrades in place, and goes down | Look again when the migrator accepts a transaction and a table name |
| **7. Queues**, studied, webhooks not moved ([ADR 0092](adr/0092-limits-migrations-and-webhook-queue-stay-rubrels-on-laravel-go-0-3.md)) | Nothing at v0.3.0; later, new kinds of jobs (renditions, AI calls) | A delivery is one row, job and log at once; the framework would keep two, through two pools. The database driver needs the `jobs` tables; the Redis driver makes deliveries depend on Valkey's persistence | A delivery signed once, retried as today, through `core/outbound`; jobs hold no rule | M for the first new kind of job, yes (sending outside) |
| **8. Mail** | New: mailables | **No SMTP**: a `mail.Transport` of ours (ADR needed for the library), through the outgoing guard; Resend and SES send directly, which `core/outbound` must cover | No mail provider the administrator did not configure | S, yes |
| **9. Authentication and sessions** | `auth.Via` around our services, so that framework features (workflows, notifications) know the actor | `auth.Session` wants a password hash and serves one user type; Rubrel signs in with a token or a passkey. No token scopes, no passkeys. **Keep** `core/auth`, its sessions, CSRF and lockout; do not adopt `auth.Session`, `EncryptCookies` or `ValidateCSRFToken` unless a review shows each current guarantee | Authorization matrix, session and CSRF tests unchanged | M, yes |
| **10. Authorization** | `auth.Ability` only where the framework asks for a decision, calling the capability registry | The registry stays the single source (ADR 0014): an ability holds no rule | One line per ability | S, yes |
| **11. Validation** | Nothing for content | Struct `Rules()` would duplicate the JSON Schema (AGENTS.md rule 1). Huma keeps validating the API and generating `api/openapi.json`: there is no first-party OpenAPI generator | OpenAPI document unchanged | not planned |
| **12. Storage** | Simple files of new features on `storage` disks | tus, imgproxy, decoding and renditions stay (ADR 0026, 0054). Cellar is unverified | Upload tests unchanged | S, yes (files) |
| **13. Server** | `App.Serve` replaces `server.Serve` | Only once the framework has read and write timeouts per route and a drain delay (question 12) | Slow clients cannot hold connections; `/ready` drains | S, no |

### Following releases

An upgrade is one pull request: read the target's `docs/upgrade.md` (inside the module: `go list -m -f '{{.Dir}}/docs' go.laravel.com`, after the bump) from the current version on, apply it to `core/foundation`, run the whole harness. The framework's `upgrading-laravel-go` skill (`github.com/laravel/go`, branch `0.x`) describes the same procedure for a generated application: `go get go.laravel.com@<version>`, read the guide, apply each "What to search for", verify. Its `go run . route:list` and its folder names do not apply here. It is not copied into `.agents/skills/`: every skill there is listed to the sites built on Rubrel (`templates/project/AGENTS.md`), which do not upgrade the framework.

Until the framework is stable, also run `apidiff` between the two tags on the packages `core/foundation` imports (`go.laravel.com`, `config`, `console`, `routing`, `web`).

## 4. Open questions

### For the framework's authors

1. What is the compatibility promise after 1.0 (semantic versioning, support window, long-term releases)? Is there a date or criteria for the stable release?
2. Is a security policy file planned in the repository? v0.3.0 has none beside the link in `README.md`.
3. Can the framework use a `*pgxpool.Pool` or an existing `pgx.Tx` we own, so one pool and one transaction serve both? Today `db.From(ctx).Pool()` hands out a `*sql.DB`.
4. Is an SMTP mail transport planned? Only Resend, SES and log ship (`docs/mail.md`).
5. Are cache tags, or an invalidation hook, planned? The cache has none; ADR 0012 needs them.
6. Can `auth.Session` run with a user type that has no password (token and passkey sign-in), and can an application have more than one user type or guard on the same routes? The docs say "an application has one `auth.Session` middleware, for one user type".
7. Can the migrations table name be set, and can a migration be supplied from an embedded SQL file without a Go function?
8. Is first-party OpenAPI generation planned, and would it read Huma, or Go handlers only?
9. Can problem+json errors (ADR 0011) be produced for every error, including router 404s and 405s, through `web.Errors.Render`?
10. Are filters or interceptors (a value modified or an operation refused in passing) in scope, beside events?
11. Can middleware observe or wrap the response of a standard handler (status, bytes, panics)?
12. Are per-route read and write timeouts and a drain delay before shutdown planned for `App.Serve`?
13. Can the kernel's trailing-slash trimming and removal of forwarded headers be turned off?

### For the owner

- **O1. Migrations. Decided 2026-12-15: the `down` files stay as the supported rollback; Rubrel keeps its own rollback command on top of the framework's runner.** To confirm again: ADR 0092 proposes to keep our runner as well, and the rollback command is not built. Do `down` files stay as a supported rollback, or does Rubrel adopt the framework's forward-only rule? `Technical.md` (Infrastructure) promises "rollback in one command"; the framework offers none.
- **O2. The admin. Decided 2026-12-15: the admin stays an API client (ADR 0046), not Inertia pages.** ADR 0028 names Inertia; ADR 0046 built the admin as a single-page application on the public API. Does the admin stay an API client, or move to Inertia pages served by the framework?
- **O3. Two pools.** No second pool exists after step 1, which opens no database through the framework. Lane 6 did not move, so there is still one.
- **O4. Dependency weight.** The framework brings MySQL, SQLite (modernc), Redis and OpenTelemetry modules into `go.mod`. They are under the allowed licenses at v0.3.0 (ADR 0001), but the binary and the audit surface grow. Measured in step 1 (`docs/MEASUREMENTS.md`): the binary of `make build` goes from 54 to 83 MB, under the 100 MB target, and resident memory grows by 7 to 10 MB (147 MB on a full cache against 150).
- **O5. Stale line.** `docs/specs/Technical.md` still says the Laravel Go license is "To be checked" (Stack table) although ADR 0001 recorded MIT on 2026-12-10, and still shows the ADR table only to 0017. Update them with the dossier export, not in this change.

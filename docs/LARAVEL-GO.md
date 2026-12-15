# Moving Rubrel onto Laravel Go

Status: working document for ADR [0059](adr/0059-adopt-laravel-go-at-its-stable-release.md) (Proposed). ADR 0001 stays Accepted: Rubrel is built to run on Laravel Go. The code that uses the standard library, Huma and our own packages is transitional.

## What was read, and how far to trust it

| Source | What it is | Used for |
| --- | --- | --- |
| Go module proxy, `go.laravel.com` | `@latest` is **v0.3.0**, published 2026-12-08T19:37Z, commit `dd3169b0f6b76af4b5de96b4a7ca2f7c3ba928a8` (origin `github.com/laravel/go-framework`, tag `refs/tags/v0.3.0`). Earlier tags: v0.1.0, v0.1.1, v0.1.2, v0.2.0. Still the latest on 2026-12-15. | The reference. |
| Source archive of tag v0.3.0 (`github.com/laravel/go-framework`, `LICENSE.md`: MIT, Laravel Holdings Inc.) | Code and the `docs/*.md` bundled in the module | Every API name below was checked here, or is marked otherwise. |
| `laravel.com/go/docs/0.x`, `laravel.com/blog/introducing-laravel-for-go` (2026-12-02) | Website documentation of the `0.x` branch | Orientation. The branch was pushed on 2026-12-14, after the tag, so a name seen only there is marked "documented on 0.x, not verified at v0.3.0". |

Rules for this document: nothing is invented; "unverified" says which source would settle it; paths are relative to the module root (`go.laravel.com@v0.3.0/`). Nothing was run: no application was built on the framework, and no benchmark was made. Every risk below is a reading of documentation and code, not a measurement.

The framework itself says it is in beta: "Releases before 1.0 may include breaking changes to APIs and configuration" (`docs/upgrading.md`, `docs/installation.md`). It requires Go 1.27 (`go.mod`), which is what Rubrel's `go.mod` already declares. No stable tag exists yet. The owner's expectation is a stable release around January 2027; no source read here confirms a date.

## 1. What Rubrel implements today, and where Laravel Go fits

Status: **available** (exists at v0.3.0 and does what Rubrel needs), **partial** (exists, but with a gap named in the row), **missing** (no first-party equivalent), **unverified** (needs the source named in the row).

"Moves" is what Rubrel code would stop owning. "Stays" is what remains ours, because of an ADR or a Rubrel rule.

| Concern | Rubrel today | Laravel Go v0.3.0 | Status | What moves | What stays | Risk |
| --- | --- | --- | --- | --- | --- | --- |
| HTTP routing and middleware | `net/http` plus a hand-written chain, `core/server/server.go` | `routing.Router` with groups and named routes; the application is an `http.Handler` (`laravel.go`, `App.ServeHTTP`); `route.Handle(pattern, http.Handler)` mounts a standard handler and leaves the body unread (`routing/router.go`, `docs/handlers.md`); `web.WrapMiddleware` adapts `func(http.Handler) http.Handler` (`web/standard.go`) | available | The mux, the middleware chain, health route, request limits and timeouts | The handlers themselves: Huma (ADR 0005), MCP, tusd, the render routes stay `http.Handler`s mounted with `route.Handle` | Defaults that run on every request and could change behaviour: `TrimStrings`, `ConvertEmptyStrings`, `SecurityHeaders`, `TrustHosts`, `HandleCORS`, a 2 MiB body limit, 16 MiB uploads, a 30 s timeout (`docs/middleware.md`, `docs/routing.md`). `TrimStrings` is a transform on `r.Transform` (`middleware/input.go`); whether it touches a body a standard handler reads itself is unverified: a test on rich-text whitespace and `null` is needed before the cut-over. Streaming (MCP) and tus uploads need the timeout and limits lifted per route |
| Request validation | JSON Schema, one source (ADR 0004, AGENTS.md rule 1), `core/validation` over santhosh-tekuri/jsonschema | Validation is per Go struct: a `Rules()` method with `validation.For` and `rule.Field` (`docs/validation.md`). No JSON Schema support found in `docs/` | missing for our purpose | Validation of framework-owned inputs only (login forms, if Laravel's login handler is ever used) | Everything content-related. Using struct rules for content would duplicate each rule by hand and break rule 1 | None if we keep it out; high if it creeps in. It must stay out of the content path |
| OpenAPI generation | Huma generates OpenAPI 3.1; `api/openapi.json`; oasdiff gate (ADR 0005) | No first-party generator: a search of the v0.3.0 source for "openapi" returns nothing. A third-party package exists (`github.com/emmajiugo/laravel-go-openapi`, built against v0.2.0 per its README); not reviewed | missing | Nothing | Huma and `core/api/humaapi` entirely | Low. Huma is mounted with `route.Handle`. Open question 8 |
| Authentication, sessions, tokens | `core/auth`: tokens with kinds, restrictions, IP and expiry (`token.go`), sessions in PostgreSQL (`session.go`), passkeys (`passkeys/`), CSRF through `http.CrossOriginProtection` (`accountshttp`) | Session auth with one user type: `auth.Session[U]`, `auth.Authenticatable` (`AuthIdentifier`, `AuthPassword`, `AuthRememberToken`), bcrypt, remember cookie, throttling (`docs/authentication.md`). Session drivers: cookie, database, redis, file, memory; `session.Store` is a three-method interface for our own (`session/store.go`). Stateless requests: a request guard through `auth.Via[U](func(*web.Request) (*U, error))` (`auth/middleware.go`). No bearer-token model, no scopes, no passkeys found | partial | The session cookie, CSRF token, login throttling and the remember cookie, if the admin sign-in is moved | Token kinds and restrictions (ADR 0013), the permission model, passkeys, account administration (ADR 0052), the audit events. They plug in through `auth.Via` and a `session.Store` backed by our tables | Sensitive zone (AGENTS.md): human review. `auth.Session` serves **one** user type, and `Authenticatable` wants bcrypt hashes: Rubrel's sign-in is by token secret and passkey, not password (ADR 0046). Whether the framework can run with no password at all is unverified; source needed: `auth/` tests for a user with an empty `AuthPassword`, or the authors' answer (question 6) |
| Authorization | `capability.Authorizer` and the single capability registry (ADR 0013, 0014, `core/capability`, `core/permission`) | `auth.Ability[U]` policy functions, `auth.Authorize`, `auth.Can`, `auth.AuthorizeFor` (`docs/authorization.md`) | partial | Nothing by default | The registry stays the only source of what an actor may do (ADR 0014). A Laravel `Ability` may wrap `Authorizer` where the framework needs a decision; it never holds a rule | Two sources of truth if abilities hold rules. Keep abilities as one-line calls into the registry |
| Database access | `pgxpool` behind adapters, depguard confines `pgx` to `core/database` and the three `postgres` packages (ADR 0002) | `database/sql` with its own drivers, PostgreSQL via `pgx/v5` (`go.mod`); `db.Select`, `db.Exec`, transactions through `ctx`; models and a query builder; `db.From(ctx).Pool()` returns the `*sql.DB` (`db/db.go`); JSON columns, a `db.Vector` type, `table.Vector` and `schema.EnsureVectorExtension` for pgvector (`docs/queries.md`, `docs/search.md`, `docs/models.md`) | partial | Pool ownership and transactions, in the last step only | Our SQL and the adapters. The models and query builder are not adopted for content (typed JSONB queries, ADR 0002, 0003): the adapters keep their SQL | Two pools (pgxpool and `database/sql`) during the transition, doubling connections. Transactions that must span an adapter call and a framework call (events after commit, jobs after commit) need one shared transaction: unverified how to give the framework an existing `pgx.Tx`; source needed: `db/` package, or the authors (question 3) |
| Migrations | Embedded `.up.sql` and `.down.sql` files, one `rubrel_migrations` table, an advisory lock, all pending run in one transaction (`core/database/migrate.go`) | Go functions listed in `migrations.All`, run in name order, recorded in a `migrations` table, **forward-only: no `down`** (`docs/migrations.md`); `db.Exec` runs raw SQL, so `.sql` files can be embedded and executed; a database lock stops two servers migrating at once; `NoTransaction` per migration; package migrations (`app.Migrations`); a schema dump | partial | The runner and the history table | The SQL files. A Laravel migration is a one-line wrapper that executes an embedded file | Our `down` files and the "rollback in one command" line of `Technical.md` (Infrastructure) have no equivalent: owner decision (question O1). The history needs a one-time bridge (copy `rubrel_migrations` rows into `migrations`). The table name is not configurable as far as read: unverified, authors' question 7 |
| Queues | None built. ADR 0018 chose Valkey; `Technical.md` sends renditions, AI calls and webhooks through queues | `queue.Dispatch`, jobs with `Handle(ctx) error`, retries, backoff, chains, batches, job middleware, failed jobs; drivers database, Redis, SQS, and a driver interface (`docs/queues.md`, `queue/redisqueue`); Redis driver works with Valkey (`docs/cache.md`, `docs/redis.md`) | available | Everything: it is new work | Job payloads and what jobs do (ours) | Valkey compatibility is stated for cache and sessions in the docs; for the queue driver, source needed: `queue/redisqueue` tests against Valkey. AI-budget and audit rules (ADR 0008, 0024) must be enforced inside jobs, not assumed |
| Scheduled tasks | `content.StartScheduler`: a ticker every 10 s in the process (`core/content/scheduler.go`) | `laravel.Tick{Name, Every, Run, When, RunOnShutdown}` for in-process repeating work (`ticks.go`); `schedule.Schedule` with cron-style frequencies, `OnOneRunner`, `WithoutOverlapping`, run by `schedule:run` from cron (`docs/scheduling.md`) | available | The ticker and its start/stop code | The function that applies due publications | The scheduler is minute-based; the 10-second cadence is a `Tick`. Ticks run per process: with several instances, publication must stay idempotent or use a lock (`cache.Lock`) |
| Events and hooks | ADR 0017: typed events, filters, interceptors, service container | `event.Listen`, `ListenAtDispatch`, `ListenQueued`, and `Listener.ContinueOnError` (`event/event.go`, `docs/events.md`); delivery waits for the commit. **No filters or interceptors** (nothing found) | partial | Events (ADR 0017 already says so) | Filters, interceptors and the service container: our own, behind our interface | ADR 0017's text matches v0.3.0. Event payloads are our types; `laravel.Package` and `Registrar` carry module registration (`package.go`) |
| Cache | Page cache with a tag per object read, invalidated on publish (ADR 0012, `core/render/pagecache`) | `cache.Remember`, locks, counters, stores memory, database, Redis (also Valkey), failover, our own through `cache.Store` (`cache/cache.go`). **No tags** | partial | Key/value cache, locks and rate-limit counters | Tag invalidation and the page cache (ADR 0012). A `cache.Store` can sit under them as the byte store | Tag semantics must not be re-created inside the framework's cache |
| Mail | None | Mailables, transports Resend, SES, log, failover, our own through a transport interface (`docs/mail.md`, `mail/`). **No SMTP** (a search of the source finds none) | partial | New feature; written on the framework | A custom transport if SMTP is required | Hosts that only offer SMTP need our transport. Authors' question 4 |
| Storage | `core/media`: S3 storage, tusd uploads, imgproxy (ADR 0026, 0049) | `storage` disks: local, public, S3 and S3-compatible with `AWS_ENDPOINT`, path-style option, temporary URLs and temporary upload URLs, read-through disks (`docs/filesystem.md`) | partial | Only simple file storage for new features | tusd, imgproxy, decoding and renditions (ADR 0026, 0054) | Cellar compatibility is plausible (S3-compatible endpoint) but unverified: source needed, a test against Cellar |
| Configuration | Environment read in `cmd/rubrel/run.go` through a `getenv` function | `.env` plus real environment, typed `config.Config`, `env.String/Int/Bool/List/Require`, validation at start, `Configure` hook, own settings in `services.New` (`docs/configuration.md`) | available | `.env` loading and the typed config | Variable names (`RUBREL_*`), kept stable for operators | Operators' variables must not be renamed. `APP_ENV` defaults to `production`, `APP_KEY` is required for cookies |
| CLI commands | `rubrel [serve]`, `admin`, `recover`, `openapi` in `cmd/rubrel` | `laravel.Command` (`Name`, `Description`, `Flags`, `Run(ctx, *console.Console)`), registered in `Options.Commands`; the binary runs `./app <command>`; built-in `migrate`, `queue:work`, `schedule:run` (`docs/console.md`) | available | Argument parsing and the `serve` entry | `admin` must keep printing the token on stdout alone (scripts capture it); `go:generate` of `openapi` | `serve` becomes the framework's `serve`: signal handling and graceful shutdown (`SERVER_SHUTDOWN_TIMEOUT`) must be re-tested |
| Testing | `go test`, Postgres test database (`RUBREL_TEST_DATABASE_URL`, `core/database/databasetest`), coverage ratchet | `laraveltest.New`, `RefreshDatabase`, fakes for mail, queue, events, storage, time travel (`docs/testing.md`) | available | Nothing in the current suites | All current tests. New code may use the fakes | The "no loss of tests" condition (ADR 0059): the test count and coverage may only go up |
| Logging | `log/slog`, depguard bans `log` | `log/slog` is the logger; request id, job and command tags; `LogHandler` option; OpenTelemetry tracing from an OTLP endpoint (`docs/logging.md`, `docs/tracing.md`) | available | Log setup, request id, tracing (Technical.md asks for OpenTelemetry) | Our personal-data filtering in log handlers | `LOG_*` variables replace ours; `Logger` option keeps a logger of our own |
| Health | Not implemented as `/health` and `/ready` (Technical.md, Observability) | `/up`, configurable path, answered before middleware (`docs/routing.md`) | partial | `/up` | `/ready` (database and Valkey check) stays ours, mounted as a route | Naming: `/health` requested in Technical.md, `/up` is the default; set `Routes.Health` |
| Admin pages | A single-page application on the public API (ADR 0046) | Inertia with React, Vite, SSR (`docs/inertia.md`). ADR 0028 chose Inertia | unverified | Possibly the admin shell | The editor and all admin code | ADR 0046 built the admin as an API client, not Inertia pages. Whether to serve it through Inertia is open (question O2). Source needed: `docs/inertia.md` read against the admin's shape |

### Not mapped, because Rubrel does not implement it yet

Durable workflows (site agents, ADR 0016: `workflow` package, five tables, `docs/workflows.md`), real time (Reverb, `docs/broadcasting.md`), notifications, rate limiting (`docs/rate-limiting.md`, ours is `core/auth/ratelimit.go` for sign-in), feature flags, search (`docs/search.md`, has database full text and pgvector engines; ADR 0027 decides what Rubrel uses). Read them when the feature is built; none of them blocks the first steps below.

## 2. What must stay independent

The framework is the foundation, not the model. Three boundaries keep it replaceable and keep the product's own rules in one place.

**The rendering interface (ADR 0038).** `render.Engine` takes a `context.Context` and a resolved `View` and returns a `Page`. It never sees `*web.Request`, a session, a route or the database. The view builder and the page cache sit in Go above it. The framework therefore touches rendering at one point only: the route that calls the view builder and writes the `Page`. Everything under `core/render` (`react`, `templengine`, `markdown`, `pagecache`) keeps its imports as they are, and no `go.laravel.com` package is allowed there.

**The `core/` boundaries.** `core/content`, `core/capability`, `core/permission`, `core/media`, `core/auth` and the rest are services over interfaces. The framework appears in two places only:

1. one adapter package (proposed: `core/foundation`, named in the first step) that builds the `laravel.App` from `laravel.Options`, registers our handlers, commands, ticks, listeners and jobs, and exposes small interfaces the core already needs (`Scheduler`, `Queue`, `Events`, `Mailer`);
2. `cmd/rubrel`, which calls the adapter.

Handlers keep the signature `http.Handler` (Huma, MCP, render, tus). Services keep taking `context.Context` and plain types, never `*web.Request`.

**The depguard rules** (`harness/golangci.yml`). Today they confine `pgx`, Huma, jsonschema and tusd to one package each. The same mechanism confines the framework. The rule to add in the step that adds the dependency (this PR does not edit the harness, which is a protected zone):

```yaml
laravel-adapter:
  files: ["$all", "!**/core/foundation/*.go", "!**/cmd/rubrel/*.go"]
  deny:
    - pkg: go.laravel.com
      desc: only core/foundation and cmd/rubrel use Laravel Go; services stay on interfaces (ADR 0001, 0059)
```

The existing rules stay: `pgx` stays behind `core/database` and the postgres adapters until the last step; Huma stays behind `core/api/humaapi` (ADR 0005); tusd behind `core/media/tus`; MCP behind `core/mcpserver`; `jsonschema` behind `core/validation`. A new rule in the same style would forbid `go.laravel.com/validation` and `go.laravel.com/model` outside the adapter, which keeps AGENTS.md rule 1 true.

How it sits: `laravel.New(Options)` returns an `*App` that is an `http.Handler`. Its routes mount our handlers with `route.Handle`. The framework owns the outer edge (process, config, logs, CLI, workers, ticks) and our services stay inside it.

## 3. Migration plan

Every step is one pull request that can be reverted alone. Each keeps the test count unchanged or higher and the coverage ratchet where it is (AGENTS.md: no gate is weakened). A step that fails its test is not merged; it does not move the next one.

**Step 0: the gates (the day the stable release lands).** All four are conditions of ADR 0059; none is skipped.

1. A stable tag, no `-beta` or `v0.x`, is on the module proxy (`curl https://proxy.golang.org/go.laravel.com/@v/list` and `@latest`), and the upgrade guide at that tag (`docs/upgrade.md`) is read from v0.3.0 forward. At v0.3.0 it lists two releases and, for v0.3.0, API breaks such as the CSRF `419` to `403` change and the removal of maintenance mode.
2. License: the module and every dependency pass `go-licenses` against `harness/licenses-allowlist.txt` (ADR 0001 recorded this for v0.3.0; it is repeated for the stable tag). Direct dependencies at v0.3.0 include pgx, go-redis, mysql driver, sqlite (modernc), OpenTelemetry, `golang.org/x/*`, `rs/cors`, `godotenv` (`go.mod`); check the list again.
3. `govulncheck` and `osv-scanner` on the build, and a security review of what the framework does in the sensitive zones before it replaces ours: sessions, CSRF, cookies encryption, request guards, uploads (`docs/session.md`, `docs/csrf.md`, `docs/encryption.md`). The repository has no `SECURITY.md` at v0.3.0 (the README links to a policy on GitHub); the reporting channel is confirmed before relying on it.
4. No loss of the existing tests: record the test count and the coverage numbers on `main`; every step compares against them.

**Step 1: the adapter, with nothing moved.** Add `go.laravel.com` to `go.mod` at the stable tag. Add `core/foundation` with compile-only contract tests: they name each framework identifier Rubrel uses (`laravel.Options`, `routing.Router.Handle`, `web.WrapMiddleware`, `auth.Via`, `session.Store`, `cache.Store`, `laravel.Tick`, `event.Listener`, `queue.Dispatch`) so a break fails the build in one place. Add the depguard rule of section 2. Add the AI skills and the checks of "Following API changes" below. Reversal: delete the package.

**Step 2: an outer handler around the current server.** `laravel.New` builds the application; one bare route sends everything to today's `server.Handler` with `route.Handle`. Remove or replace each default global middleware that changes what Rubrel already does (`TrimStrings`, `ConvertEmptyStrings` through `m.Remove`; `SecurityHeaders`, `TrustHosts`, `HandleCORS` decided one by one against our own headers and CSP), lift the body limit and timeout on upload, MCP and tus routes, set `Routes.Health`. A spike must first answer, by test: does `Handle` with the pattern `/` catch every method and path, including `HEAD`; are bodies byte-identical; do streaming responses flush. Reversible by an environment switch (`RUBREL_FOUNDATION=std` serves the old server directly), kept for one release.

**Step 3: logging and tracing.** Use the framework's `slog` setup, request id and OTLP tracing; keep our personal-data filter through `LogHandler`. Reversal: unset the OTLP variables and keep `LOG_FORMAT`.

**Step 4: CLI.** Move `serve`, `admin`, `recover`, `openapi` to `laravel.Command`. The output contract of `admin` (token alone on stdout) has a test before and after. Add `migrate` later (step 10).

**Step 5: ticks.** Replace `StartScheduler` with a `laravel.Tick` (`RunOnShutdown` false). Multi-instance behaviour is tested with two processes on one database.

**Step 6: events.** Build ADR 0017's event layer on `event.Listen`; filters and interceptors stay ours behind the same interface.

**Step 7: queues on Valkey.** First real use. Configure the Redis queue driver against Valkey (test with a Valkey container, as ADR 0018 says), then add the first job (a rendition, ADR 0049). Jobs call services; they hold no rules.

**Step 8: cache store and locks.** A `cache.Store` implementation backed by Valkey for locks and counters; `pagecache` keeps its tags (ADR 0012).

**Step 9: new features on the framework only** (mail, then workflows for site agents): no migration of old code; each one is written on the framework behind the adapter's interfaces.

**Step 10: sessions and guards (human review).** Plug the existing token and session services through `auth.Via` and a `session.Store` over our tables. The framework's own `auth.Session` login is not adopted until question 6 is answered. Passkeys and token kinds do not move. Reversal: the adapter switch of step 2 covers the sign-in routes.

**Step 11: database, last.** One pool, or two with a documented size split; migrations bridged: embedded SQL executed by `migrations.All` entries, `rubrel_migrations` rows copied into `migrations` in one migration, `down` files kept in the repository for emergencies until the owner decides (O1). Reversal needs the old runner kept for one release.

### Using the framework's AI skills

At v0.3.0 each new application ships `AGENTS.md`, `CLAUDE.md` and eight Agent Skills under `.agents/skills/`: `writing-laravel-go-apps`, `database-and-models`, `validation-and-input`, `auth-and-authorization`, `queues-and-workflows`, `testing-laravel-go-apps`, `inertia-frontend`, `upgrading-laravel-go` (`docs/development.md`). The module also bundles its guides for the exact version, and `writing-laravel-go-apps/scripts/docs-path.sh` prints their path from `go.mod`. Rubrel is not a generated application, so none of this is installed by default.

- Install only two things, in step 1: `upgrading-laravel-go` and `docs-path.sh`, from the framework's starter repository (`github.com/laravel/go`, branch `0.x`; path documented in `docs/upgrading.md`). Read them before copying; they assume a module named `app` and `go run . route:list`, which Rubrel does not have: adapt both to `github.com/rubrel/rubrel` and the adapter package.
- Do not install `database-and-models`, `validation-and-input` or `inertia-frontend`: they push struct rules and models, which AGENTS.md rule 1 and ADR 0002 forbid for content.
- Register the two skills in `AGENTS.md` (ADR 0021) so every agent upgrades the same way.
- An upgrade is one PR: bump the module, read `docs/upgrade.md` (the framework ships it inside the module, newest release first, with what to search for), apply it to the adapter only, run the full harness.

### Following API changes

1. **Contract tests** in `core/foundation` (step 1): a build break names the identifier that moved.
2. **`apidiff` between tags** (`golang.org/x/exp/cmd/apidiff`; `golang.org/x/exp` is already a dependency): run it on the packages the adapter imports, from the old to the new version, and read the result next to `docs/upgrade.md`.
3. **A nightly job** (Harness "Nightly" timing) builds and tests against `go.laravel.com@latest` and opens a ticket on failure, so a break shows before the upgrade PR, as the existing nightly gates do.
4. **`docs/upgrade.md`** at the target tag is read in full; each "What to search for" line is run against the repository.
5. Dependabot-style bumps are not merged without the harness.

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
11. Do `TrimStrings` and `ConvertEmptyStrings` apply to a body read by a handler mounted with `route.Handle`? (The docs say the body is left unread.)

### For the owner

- **O1. Migrations. Decided 2026-12-15: the `down` files stay as the supported rollback; Rubrel keeps its own rollback command on top of the framework's runner.** Do `down` files stay as a supported rollback, or does Rubrel adopt the framework's forward-only rule? `Technical.md` (Infrastructure) promises "rollback in one command"; the framework offers none.
- **O2. The admin. Decided 2026-12-15: the admin stays an API client (ADR 0046), not Inertia pages.** ADR 0028 names Inertia; ADR 0046 built the admin as a single-page application on the public API. Does the admin stay an API client, or move to Inertia pages served by the framework?
- **O3. Two pools.** Is a temporary double pool acceptable while step 11 is pending, or is step 11 a precondition of production use of any framework-backed feature?
- **O4. Dependency weight.** The framework brings MySQL, SQLite (modernc), Redis and OpenTelemetry modules into `go.mod`. They are under the allowed licenses at v0.3.0 (ADR 0001), but the binary and the audit surface grow. Is the measured binary size (`docs/MEASUREMENTS.md`) a limit for step 1?
- **O5. Stale line.** `docs/specs/Technical.md` still says the Laravel Go license is "To be checked" (Stack table) although ADR 0001 recorded MIT on 2026-12-10, and still shows the ADR table only to 0017. Update them with the dossier export, not in this change.

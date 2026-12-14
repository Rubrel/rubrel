# 0059. The Go standard library and Huma instead of Laravel Go

- Status: Proposed
- Date: 2026-12-14
- Deciders: Olivier
- Target version: MVP
- Concerns: [0001](0001-laravel-go-as-application-foundation.md), which stays Accepted until this one is
  decided. Also affects [0017](0017-typed-extension-points.md) and [0046](0046-admin-sessions-and-admin-app.md).

## Context

[0001](0001-laravel-go-as-application-foundation.md) puts the core on Laravel Go, isolated behind our
own interfaces while it is in beta. The code never took the dependency: `go.mod` does not name
`go.laravel.com`, and `docs/GETTING-STARTED.md` records the choice as open ("either adopt it or
supersede the ADR"). Meanwhile the POC has been built, and every part has an answer of its own.

| 0001 expected from Laravel Go | What the code uses today |
| --- | --- |
| Routing, middleware | `net/http` (`ServeMux` and a hand-written middleware chain), Huma for the API and its OpenAPI 3.1 ([0005](0005-huma-for-the-public-api-behind-our-layer.md)) |
| Authentication, sessions | `core/auth`: API tokens, sessions in PostgreSQL, passkeys with `go-webauthn`, `http.CrossOriginProtection` plus a CSRF token |
| Database, migrations | `pgx` behind adapters, a small migrator over embedded SQL files (`core/database`) |
| Queues | None. Scheduled publishing is a ticker in the process (`core/content/scheduler.go`) |
| Durable workflows | None |
| Inertia | None: the admin is a single-page application on the public API ([0046](0046-admin-sessions-and-admin-app.md)) |
| Reverb (real time) | None |

The other foundations in use are `log/slog`, the official MCP SDK, `jsonschema`, `tusd` and `templ`.
Depguard keeps the database driver, Huma, `jsonschema` and `tusd` behind one package each.

On 2026-12-14 the latest Laravel Go release on the Go module proxy is still v0.3.0 (2026-12-08).

## Decision (proposed)

Stay on what is used: the Go standard library, Huma for the API, and focused libraries behind our own
packages. Do not adopt Laravel Go for the MVP.

Look again when Laravel Go reaches 1.0, or before writing the first job queue, whichever comes first.

## Trade-offs

What staying gives:

- No beta framework under authentication, routing and publishing. The standard library keeps the Go 1
  compatibility promise.
- A short list of direct dependencies, each replaceable on its own.
- No rework: adopting Laravel Go now means rewiring a server that exists and is tested, and moving or
  adapting authentication and sessions, which are sensitive zones, for no new feature today.

What it costs:

- **We own the security code.** Sessions, CSRF, rate limiting and token handling are ours, with every
  mistake in them. A framework used by many would have more eyes on these.
- **Queues are still to be built.** `docs/specs/Technical.md` sends everything slow (renditions, AI
  calls, webhooks) through Laravel Go queues with retries. We will have to choose a queue library or
  write one.
- **Durable workflows too.** Site agents are specified on them. This is the part that would be the
  most expensive to write ourselves.
- **Typed events** ([0017](0017-typed-extension-points.md)) were to sit on `go.laravel.com/event`, and
  modules on `laravel.Package`. Neither exists yet; both would be our own code.
- **Real time** (Reverb) would need another answer for presence or collaborative editing.
- Developers coming from Laravel find its spirit in the code style, not its API. The product is also
  presented as "Go (Laravel Go + PostgreSQL)".

Not compared: performance and memory. No prototype on Laravel Go was built or measured.

## Alternatives

- **Adopt Laravel Go now, as 0001 says.** Gets queues, workflows, events and real time from one vendor
  with a large community behind it. Costs the rework above on a 0.x API that may break at each release,
  and roadmap timing that is not ours.
- **Adopt it only for queues and workflows, later.** Keeps HTTP and authentication as they are. Whether
  those parts can be used without the rest of the framework has not been checked.

## Consequences if accepted

To be done in a separate change, not before the decision:

- mark 0001 superseded by this ADR;
- update the mentions of Laravel Go in `AGENTS.md`, `README.md`, `docs/DECISIONS.md`,
  `docs/specs/Technical.md`, `docs/specs/Vision-and-functional.md`, the package comment of
  `core/server` and the depguard comment in `harness/golangci.yml`;
- amend 0017 (events and packages) and 0046 (which waits for Laravel Go routing to revisit Inertia).

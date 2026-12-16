# 0059. Adopt Laravel Go now, on its 0.x releases

- Status: Accepted
- Date: 2026-12-16 (first proposed 2026-12-15)
- Deciders: Olivier
- Target version: MVP
- Source: `docs/DECISIONS.md`, `Foundation › Language and framework`; `docs/LARAVEL-GO.md`
- Refines: [0001](0001-laravel-go-as-application-foundation.md), [0005](0005-huma-for-the-public-api-behind-our-layer.md), [0017](0017-typed-extension-points.md), [0038](0038-rendering-interface-pure-engines-over-a-resolved-view.md)

## Context

[0001](0001-laravel-go-as-application-foundation.md) puts the core on Laravel Go, isolated behind our own interfaces while the framework is in beta. The code had not taken the dependency: the server, sessions, migrations and scheduler were written on the standard library, Huma and our own packages.

The first version of this decision waited for a stable release, expected around January 2027. On 2026-12-16 the latest release is still v0.3.0 (2026-12-08), MIT, Go 1.27, and releases before 1.0 may break APIs and configuration. The framework ships a per-release upgrade guide and AI skills to follow those changes.

## Decision

**Rubrel adopts Laravel Go now, on its current 0.x release** (owner decision of 2026-12-16). It does not wait for the stable release; upgrades are done with the framework's upgrade guide and AI skills. The move is made layer by layer, following `docs/LARAVEL-GO.md`: the application first, the database and the sessions under human review.

Every step holds these conditions:

1. **License**: the framework and its dependencies are MIT-compatible under [0010](0010-mit-core-license-compatible-dependencies-only.md) (`go-licenses`).
2. **Security**: `govulncheck` and `osv-scanner` are clean, and what the framework does in a sensitive zone (sessions, CSRF, cookie encryption, request guards, uploads) is reviewed before it replaces any of our code there.
3. **No loss**: no test is dropped, the coverage ratchet and every other gate stay, the OpenAPI contract and the `down` migrations are kept.

A layer that cannot move without losing a guarantee keeps a bridge, and the gap is reported.

What does not change:

- `go.laravel.com` is imported by one adapter package, `core/foundation`, enforced by depguard.
- The rendering interface of [0038](0038-rendering-interface-pure-engines-over-a-resolved-view.md) never sees the framework.
- Huma stays the API layer and the OpenAPI source ([0005](0005-huma-for-the-public-api-behind-our-layer.md)); handlers are plain `net/http`.
- JSON Schema stays the single validation source ([0004](0004-json-schema-as-single-source-validated-by-jsonschema.md)).
- The capability registry ([0014](0014-single-capability-registry.md)), the token model ([0013](0013-permission-and-token-model.md)) and tag invalidation of the page cache ([0012](0012-cache-and-invalidation-strategy.md)) stay ours.
- The `down` migrations stay the supported rollback, and the admin stays a client of the public API (ADR 0046), not Inertia pages (owner decisions of 2026-12-15).

## Consequences

- Application, configuration, routing, middleware and the lifecycle of `rubrel serve` are on the framework. The HTTP server itself, the access log and panic recovery stay ours, for the reasons in `docs/LARAVEL-GO.md`.
- A release may break the build or change a default. It breaks in one package, and the dispatch tests compare what handlers receive with what was sent.
- The framework links its Redis, OpenTelemetry and gRPC modules whether they are used or not: the binary of `make build` grows from 54 to 83 MB (38 to 58 MB with the release flags), under the 100 MB target.
- Resident memory grows by 7 to 10 MB. With a full page cache it is 147 MB against the 150 MB target of [0058](0058-server-memory-limit-and-page-cache-budget.md), and 170 MB after API load on it (160 before): `docs/MEASUREMENTS.md`.
- The framework adds routes of its own (two folders served under `/storage` by default). They are turned off, and a test holds the router to Rubrel's routes.

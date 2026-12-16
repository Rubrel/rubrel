# 0059. Adopt Laravel Go at its stable release

- Status: Proposed
- Date: 2026-12-15
- Deciders: Olivier
- Target version: MVP
- Source: `docs/DECISIONS.md`, `Foundation › Language and framework`; `docs/LARAVEL-GO.md`
- Refines: [0001](0001-laravel-go-as-application-foundation.md), [0005](0005-huma-for-the-public-api-behind-our-layer.md), [0017](0017-typed-extension-points.md), [0038](0038-rendering-interface-pure-engines-over-a-resolved-view.md)

## Context

[0001](0001-laravel-go-as-application-foundation.md) puts the core on Laravel Go, isolated behind our own interfaces while the framework is in beta, and stays Accepted. The code has not taken the dependency yet: `go.mod` does not name `go.laravel.com`, and the server, authentication, sessions, migrations and scheduler are written on the standard library, Huma and our own packages. That code is transitional.

On 2026-12-15 the latest release on the Go module proxy is v0.3.0 (2026-12-08, commit `dd3169b`). It is MIT (`LICENSE.md`), requires Go 1.27 like our `go.mod`, and states that releases before 1.0 may break APIs and configuration. The owner expects a stable release around January 2027, and the framework ships AI skills and a per-release upgrade guide (`docs/upgrade.md`) to follow its changes.

`docs/LARAVEL-GO.md` maps each concern to the framework at v0.3.0 and plans the move.

## Decision

**Rubrel adopts Laravel Go at its stable release**, following the plan in `docs/LARAVEL-GO.md`: small reversible pull requests, the outer edge first (handler wrapping, logs, commands, ticks, events, queues, cache store), sessions and guards under human review, the database last.

Four conditions are gates. Adoption starts only when all four hold, and a stable-release candidate that fails one waits:

1. **A stable tag** is on the module proxy: no `v0.x`, no beta marker, and `docs/upgrade.md` of that tag has been read from v0.3.0 forward.
2. **License**: the module and all its dependencies are MIT-compatible under [0010](0010-mit-core-license-compatible-dependencies-only.md), checked with `go-licenses` against `harness/licenses-allowlist.txt` on the stable tag.
3. **Security review**: `govulncheck` and `osv-scanner` are clean on the build, and a review of the framework's sessions, CSRF, cookie encryption, request guards and upload handling is done and recorded before it replaces any of our code in these zones (AGENTS.md, sensitive zones).
4. **No loss of the existing tests**: the number of tests and the coverage ratchet on `main` at the start can only go up at every step; no gate is weakened.

What does not change:

- Third-party building blocks stay behind our own interfaces. `go.laravel.com` is imported only by one adapter package and `cmd/rubrel`, enforced by a depguard rule added with the first step (the harness is not edited by this ADR).
- The rendering interface of [0038](0038-rendering-interface-pure-engines-over-a-resolved-view.md) never sees the framework.
- Huma stays the API layer and the OpenAPI source ([0005](0005-huma-for-the-public-api-behind-our-layer.md)): the framework has no first-party OpenAPI generator at v0.3.0.
- JSON Schema stays the single validation source ([0004](0004-json-schema-as-single-source-validated-by-jsonschema.md)); the framework's struct rules are not used for content.
- The capability registry ([0014](0014-single-capability-registry.md)), the token model ([0013](0013-permission-and-token-model.md)) and tag invalidation of the page cache ([0012](0012-cache-and-invalidation-strategy.md)) stay ours; the framework carries them, it does not define them.

## Consequences

- Queues, scheduling, events, mail and durable workflows (site agents, [0016](0016-site-agents-dedicated-role-mandatory-draft-log.md)) are built on the framework instead of written by hand. Typed events follow [0017](0017-typed-extension-points.md) as already written.
- Open points need the owner or the framework's authors before the steps they block (`docs/LARAVEL-GO.md`, section 4): rollback and `down` migrations, the admin as API client or Inertia, the temporary double database pool, a user type without password, SMTP, cache tags.
- Until a stable tag exists, nothing here changes the code. Each step records the framework version it was built on, and upgrades go through `docs/upgrade.md`, `apidiff` and a nightly build against the latest release.
- This ADR becomes Accepted when the owner approves it, which does not start any step by itself: step 0 of the plan (the four gates) does.

## Owner decisions (2026-12-15)

- Migrations: the `down` files stay as the supported rollback (question O1 of `docs/LARAVEL-GO.md`).
- The admin stays a client of the public API (ADR 0046); it does not move to Inertia pages. ADR 0028's Inertia line is therefore not followed; its shadcn/ui and Lucide lines stand.

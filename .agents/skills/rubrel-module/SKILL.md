---
name: rubrel-module
description: Add behaviour to Rubrel as a Go package behind the core's interfaces, expose an action through the capability registry (API, MCP, palette, agents), and know where compiled modules stand. Use when a task adds a feature that is not a collection, a block or a theme, adds an action an AI client or the command palette should run, or asks how to write a module.
---

# Create a module

## Where modules stand

ADR 0009 says modules are Go packages compiled into the binary, and ADR 0017 specifies their extension points
(typed events, filters, interceptors, a service container). **That package, `core/extension`, does not exist in
this version** (lane F of `docs/ROADMAP-STATUS.md`, F-EXT-01 to 03). Check before you rely on this paragraph:
`ls core/extension` and read the status table in `docs/ROADMAP-STATUS.md`. If it exists now, follow its README
and ADR 0017 and treat the rest of this skill as the older way.

Until then, a "module" is an ordinary package under `core/`, written so that it can be moved behind
`core/extension` later:

- It owns its types and exposes a small interface; callers depend on the interface, never on its adapters.
  Third-party building blocks stay behind our own package (`harness/golangci.yml` has depguard rules: `pgx` only in
  `core/database` and the `postgres` packages, the JSON Schema library only in `core/validation`).
- It follows `docs/LARAVEL-GO.md`, section 2: the project is built to run on Laravel Go, so new code keeps to the
  `core/` package boundaries and does not reach into `core/server`.
- A table needs a migration: `core/database/migrations/NNNN_name.up.sql` and `.down.sql`, the next free number.
  Migrations are a sensitive zone (human review).

## Expose an action: the capability registry

Every action exposed outside the code (REST, MCP, the command palette, site agents) is declared once in the
registry (ADR 0014, `core/capability`). Never write a tool by hand for one surface.

```go
err := registry.Register(
	capability.New[Input, Output]("articles.touch", "entries:articles.update"). // domain.name in camelCase; a permission, mandatory
		Title("Touch").Description("Mark an article as seen.").
		Input(inputSchema).Output(outputSchema). // JSON Schema 2020-12 strings
		Expose(capability.Palette).              // the surfaces; add .Destructive() if a person must confirm
		Handle(touch),
)
```

Rules the registry enforces: the permission is checked first, the input is validated against its schema, and so
is the output. MCP and agents can never be given a capability whose permission is publish, delete, settings,
users, schema or extensions (`ForbiddenToTokens`, ADR 0013, ADR 0016).

Where to declare, in this version:

- Per-collection capabilities are generated: `core/entrycapability` (read and draft, for MCP and agents) and
  `core/publishing` (the workflow, trash and duplicate, for the API and the palette). Add a transition or an
  action there, with the collection's permission, rather than a parallel list.
- `entrycapability.Catalog.Registry` builds the registry. It is served to the palette by
  `GET /api/v1/palette/capabilities` and `POST /api/v1/palette/run` (`core/api/palette.go`), and to MCP by
  `core/mcpserver`. A handler reads the caller with `auth.PrincipalFrom(ctx)` and must apply what the registry
  cannot see: the own scope and the field rules. Call the `content.Service` methods, which apply them, never the
  repository.

## Check

- Tests next to the code, citing the requirement (`F-IA-06`...). Test refusals as much as successes: a role without
  the permission, a role with an `own` scope on someone else's entry, an agent, a public token, nobody.
- `core/capability/testdata/*.json` are golden files of the exports: `go test ./core/capability -update`, then
  review the diff.
- A new route changes `api/openapi.json` and the authorization matrix (`rubrel-harness`).
- Anything that touches publishing, permissions, extension execution, data migrations or calls to AI providers is
  a sensitive zone: say so in the pull request.

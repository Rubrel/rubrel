---
name: rubrel-module
description: Write a Rubrel module: a Go package compiled into the server that listens to events, filters values, refuses or wraps operations, replaces a service, runs tasks, adds actions to the capability registry (API, MCP, palette, agents) or declares help. Use when a task adds behaviour that is not a collection, a block or a theme, reacts to content changes, checks publications, adds an action an AI client or the command palette should run, or asks how to write a module.
---

# Create a module

A module is a Go package compiled into the server (ADR 0009, ADR 0100). It lists everything it does in its manifest;
a module of a site does nothing until an administrator accepts that list in the admin, under "Extension points".
**Accepting is consent, not a sandbox**: compiled code can do whatever the server can. Say so to whoever installs one.

## What a module can attach

Read `docs/EXTENSION-POINTS.md` (generated) for the events, filters, interceptors and services of this version.

| To | In the manifest | In `Register` | Time limit, and what a failure does |
| --- | --- | --- | --- |
| React to a committed fact | `extension.Listening(event)` | `extension.On(r, event, f)` | 2 s; nothing changes |
| Change a value | `points.PageMeta.Capability()` | `points.PageMeta.Add(r, f)` | 250 ms; the value stays |
| Refuse or wrap an operation | `points.Publish.Capability()` | `points.Publish.Add(r, f)` | 2 s; **the operation is refused** |
| Replace a service | `points.SearchIndex.Capability()` | `points.SearchIndex.Replace(r, s)` | none; from the next start |
| Run a task | `extension.Running("name")` | `r.Task(extension.Task{...})` | its interval, 10 minutes at most |
| Add an action | `extension.Providing(action)` | `r.Action(action)` | 30 s; the caller gets an error |
| Declare help | `extension.Help("screen.x")` | `r.Help("en", entries)` | none |

**Not possible yet**: collections, fields, blocks, routes, admin screens or migrations given by a module. Do not work
around it from a module: say what is missing. Such a feature is a package under `core/` for now, behind a small
interface of its own.

## Write it

Start from `core/modules/mediarights`, the first part of the core written as a module, and its test.

```go
type Module struct{}

func (*Module) Manifest() extension.Manifest {
	return extension.Manifest{
		ID: "house-rules", Name: "House rules", Version: "1.0.0",
		Description:  "Refuses to put an entry online without a title.",
		Capabilities: []extension.Capability{points.Publish.Capability()},
	}
}

func (*Module) Register(r *extension.Registrar) {
	points.Publish.Add(r, func(ctx context.Context, p points.Publication, next func() error) error {
		if !strings.Contains(p.Data, `"title"`) {
			return extension.Refuse("Give the entry a title first.") // shown to the person
		}
		return next()
	})
}
```

- The manifest and `Register` must say the same thing: the server does not start otherwise, and tells why. An update
  that does more stops the module until it is accepted again.
- Honour `ctx`. Go cannot stop a goroutine: a call out of time goes on, and a module with 8 of them is not called.
- An interceptor calls `next` once, or refuses. It cannot change the operation: use a filter.
- A task runs on every instance: make it safe to run twice, and to stop in the middle.
- A listener runs after the commit. It cannot undo anything; to refuse, intercept.
- Services a module needs are fields of its struct, set where the server is put together.

## Install it

- **A module of a site**: list it in `siteModules` in `cmd/rubrel/modules.go`, build, then accept it in the admin
  (permission `extensions.manage`, recent proof of identity). Order in the list is the order at equal priority.
- **A module of the core**: `core/modules/modules.go`. It always runs and cannot be stopped. Then `make generate`.
- **A new extension point**: `core/extension/points`, with plain values only, and a function option on the service so that
  it does not depend on `core/extension`. It is a public API: justify it in the pull request, then `make generate`.

## Expose an action: the capability registry

Every action exposed outside the code (REST, MCP, the command palette, site agents) is declared once in the
registry (ADR 0014, `core/capability`). Never write a tool by hand for one surface. The declaration is the same in a
module, given to `r.Action`, and in the core, given to `registry.Register`.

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

- Register the module in a test with `extension.NewHost`: it reports every mistake of the manifest. Test what happens
  when it fails or is slow, not only when it works. `cmd/rubrel/modules_test.go` drives one through the whole server.
- Tests next to the code, citing the requirement (`F-IA-06`...). Test refusals as much as successes: a role without
  the permission, a role with an `own` scope on someone else's entry, an agent, a public token, nobody.
- `core/capability/testdata/*.json` are golden files of the exports: `go test ./core/capability -update`, then
  review the diff.
- A new route changes `api/openapi.json` and the authorization matrix (`rubrel-harness`).
- Packages under `core/` keep to their boundaries: third-party building blocks stay behind our own package
  (`harness/golangci.yml`), and `go.laravel.com` only in `core/foundation` (`docs/LARAVEL-GO.md`).
- Anything that touches publishing, permissions, extension execution, data migrations or calls to AI providers is
  a sensitive zone: say so in the pull request.

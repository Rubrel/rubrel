# 0017. Typed extension points: events, filters, interceptors and service container

- Status: Proposed (Olivier's review)
- Date: 2026-12-10
- Target version: MVP (to be validated by the POC)
- Source: `docs/specs/Technical.md`, `Extensions › Events, filters and overrides`

## Context

Modules (ADR 0009) must be able to react to what happens, modify a value in passing, refuse an operation and replace an entire service. This is what WordPress hooks allow, but through names given as strings: no typing, silent typos, an order that depends on file loading.

The core is itself written as a set of modules that use this API (ADR 0009). If it is incomplete or poorly designed, everything else suffers, hence this decision before the POC.

What Laravel Go v0.3.0 (ADR 0001) provides, based on reading its code:

- **Typed events** (`go.laravel.com/event`):
  - the Go type of the value serves as its identity (`Listen[E]`);
  - by default, delivery waits for the transaction to commit;
  - `ListenAtDispatch` runs inside the transaction, `ListenQueued` goes through the queue, `ContinueOnError` lets the following listeners run.
- **Packages**: `laravel.Package` and `Registrar` register routes, migrations, listeners, jobs and commands.
- **Services**: `Registrar.Services` and `ServicesOf[T]` give a package its own services value. This is not a container that would allow replacing the implementation of an interface.
- **Nothing equivalent** to filters or interceptors.

## Decision

### Four mechanisms, one way to declare them

| Mechanism | Handler signature | Can block | Implementation |
| --- | --- | --- | --- |
| Event | `func(ctx, E) error` | No | On `go.laravel.com/event`, behind our interface |
| Filter | `func(ctx, V, A) V` | No | CMS-specific code |
| Interceptor | `func(ctx, Op, Next[Op]) error` | Yes | CMS-specific code |
| Service | `app.Bind[T](constructor)` | — | CMS-specific registry, frozen at startup |

**Declaration.** Each point is a Go variable declared once by the core or by a module. It carries a stable identifier and documentation:

```go
var Meta = filters.Declare[seo.MetaData, *entry.Entry]("seo.meta", "SEO metadata of an entry before rendering.")
var Publish = interceptors.Declare[entry.PublishOp]("entry.publish", "Publishing of an entry.")
var Published = events.Declare[entry.Published]("entry.published", "An entry has just been published.")
```

**Identifiers.**

- Go code references only the variable (`filters.Add(seo.Meta, …)`). There is no lookup by name.
- The string identifier is used only at the boundaries: WebAssembly plugin manifest, catalog, profiling bar, logs.
- Format: `domain.name` in camelCase (`entry.beforeSave`). A duplicate prevents startup.
- Renaming or removing an identifier breaks the extension API and follows the versioning rules.

### Events: react to a completed fact

- Delivery by default after the transaction commits, with a context outside the transaction.
- `.Queued()` goes through the queue: retries and failures follow Laravel Go queues.
- **Errors**: a listener's error never makes the operation fail, since it is already committed. It is logged and the other listeners still run (`ContinueOnError`).
- **Payload of a queued event**: it must be serializable. It carries identifiers and values, never a pointer or a connection. A catalog test checks this for every declared event.
- **No listener inside the transaction.** The equivalent of `ListenAtDispatch` is not offered to modules: acting before the commit is the role of interceptors.

### Filters: modify a value in passing

- **Typing**: a filter receives the value, of type `V`, and a read-only context argument, of type `A`. It returns a value of the same type and cannot change that type.
- **Errors**: a filter does not return an error. A panic is recovered: the value from before this filter is kept, the panic is logged and reported in the profiling bar. In tests and in debug mode, it makes the request fail so that it is seen immediately.
- **Cost**: with no registered handler, applying a filter must cost almost nothing. The POC measures this with a benchmark.

### Interceptors: wrap a sensitive operation

- **Chain**: each interceptor calls `next` or returns an error. An `errs.Rejected` error is presented as is to the user, the API and agents.
- **Transaction**: interceptors run inside the operation's transaction (validation, save, publishing). A refusal rolls everything back. The "after" part runs before the commit.
- **External side effects** (email, network call): they have no place in an interceptor. They go through an event, delivered after the commit.
- **Permissions**: interceptors do not change the actor. The service layer checks permissions before the chain and filters the output after it. No mechanism allows bypassing them.

### Deterministic order

- Priority first: an integer, the smallest runs first, default value 10, as in WordPress.
- At equal priority: the module registration order, then the registration order within the module. Core modules come before third-party modules; the order of third-party modules is the one in the application configuration.
- For interceptors, the first in this order is the outermost.
- The loading order of files or Go packages never has any effect.

### Service container: replace an implementation

- **Bindings**: `app.Bind[T](constructor)` associates an interface (search, storage, email…) with an implementation. The core provides the default implementation.
- **Overrides**: a module can replace it. If two modules replace the same service, startup fails, unless the application configuration designates the winner.
- **Resolution**: it happens once at startup, without reflection or automatic injection. The registry is then frozen: no binding change at runtime.
- **Access**: resolved services are accessible through the context in handlers, jobs and commands. Hypothesis to be validated by the POC: pass them through the Laravel Go services mechanism (`ServicesOf`), which accepts only one value per type and per package.

### Modules

- **Interface**: a module implements `cms.Module`, whose `Register(*cms.Registrar)` method declares its points and handlers.
- **Adapter**: `cms.Register(module)` adapts it into a `laravel.Package`. Routes, migrations and jobs thus go through the Laravel Go `Registrar`, but only through our API, in accordance with ADR 0001.

### Capabilities (ADR 0014)

Each capability in the registry automatically receives, without dedicated code:

- an interception point (`capability.Before` and `capability.After` are its two halves);
- a `capability.executed` event.

Extending a capability thereby extends what the API, MCP, the ⌘K palette and agents do with it.

### Generated catalog

- **Generation**: `go generate` runs a program that links the core modules, reads the declaration registry and writes the catalog. The catalog contains the identifiers, types, documentation, originating module, whether it can block, and queuing.
- **Formats**: Markdown for the documentation and the agents' skill, JSON for the "Extension points" page of the technical admin.
- **Check**: the existing `generate-check` gate verifies that it is up to date.

### WebAssembly plugins (ADR 0009, after v1.0)

- A plugin has access only to the events and filters listed by identifier in its manifest.
- Interceptors and the service container are reserved for Go modules.
- **Serializable types**: a point can be opened to plugins only if its types serialize to JSON that is valid against a JSON Schema (ADR 0004). The declaration states this.

### Outside the scope of this ADR

Overriding templates and block rendering through a child theme belongs to rendering (ADR 0007).

## Rejected options

- **String-named hooks (WordPress model)**: no typing, no compile-time checking, and typos go unnoticed.
- **Reflection-based automatic injection container (dig, fx)**: magic that is hard to follow, errors discovered at startup rather than at compile time, and contrary to the goal of code that agents can read.
- **Events only**: impossible to modify a value or refuse an operation cleanly.
- **Go `plugin` package**: not portable (no Windows), tied build versions, no isolation. Isolation goes through WebAssembly.

## Consequences

- **Packages**: the core gains four small public packages (`events`, `filters`, `interceptors`, `app`) and `cms.Module`. Their exact names are confirmed by the POC.
- **POC**: on the publishing of an entry, it demonstrates:
  - a queued event;
  - a filter on SEO metadata;
  - an interceptor that refuses a publishing;
  - the replacement of a service;
  - the generation of the catalog;
  - a benchmark of the filter chain.
- **Laravel Go**: its dependency stays behind the `events` package and the module adapter. An API change in v0.x affects only these two places.
- **Tests**: each mechanism provides a test double (events rely on `eventtest`). Architecture tests check that core modules import only the public API.
- **Protected zone**: every new declaration in the core is reviewed as a public API change.

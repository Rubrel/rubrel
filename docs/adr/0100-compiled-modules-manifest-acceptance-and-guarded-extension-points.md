# 0100. Compiled modules: manifest, acceptance and guarded extension points

- Status: Proposed
- Date: 2026-12-30
- Deciders: Olivier, who delegated the choices of this lane "in the best interest of users, security, reliability and
  quality"; they are recorded here for his review
- Target version: MVP
- Source: F-EXT-01, F-EXT-02, F-EXT-03; ADR 0009, 0013, 0014, 0017, 0079, 0088
- Migration: none

## Context

ADR 0009 chose Go modules compiled into the binary, and ADR 0017 their four mechanisms. Neither says how a module is
registered, what an administrator accepts, or what happens when a module fails. ADR 0017 was also written before the
content service, whose transactions make some of its signatures unsafe.

## Decision

### A module is a Go package given to the server

- `core/extension` holds `Module`: a `Manifest()` and a `Register(*Registrar)`. The composition root gives the modules to
  `extension.NewHost` in two lists: the core's, and the site's in their order of execution. No `init` registration, no
  global list, no Go `plugin`, no WebAssembly.
- The host is immutable: there is no registration at run time. What is wrong with any module stops the server from
  starting, and every problem is reported at once.

### The manifest is the list of what the module does

- It holds an id, a name, a description, a semantic version and **capabilities**: `kind:target`, from a closed list of
  kinds (listen to an event, filter a value, intercept an operation, replace a service, run a task, provide an action
  of the registry of ADR 0014, write a help text).
- `NewHost` compares the list with what the module attaches, **both ways**. More than the list would run without being
  accepted; less would ask an administrator to accept nothing.
- It is a Go value, not the `extension.json` of Technical.md: a compiled module has no file to read apart from its code.
  The JSON form comes with WebAssembly plugins.

### An administrator accepts, all or nothing

- A module of the site does nothing until a person who holds `extensions.manage` has accepted all of its capabilities.
  A module half accepted would run in a state its author never tested.
- What is stored is the list of capabilities, not the version. An update that does nothing more keeps running; one that
  does more stops until it is accepted again.
- Accepting and withdrawing need a recent proof of identity (ADR 0052) and write a line in the audit log, in the
  transaction of the change. Other instances follow within a minute.
- The core's modules are part of the product: always on, listed, not switchable.
- The acceptances are one row of `site_settings`: a handful of modules needs no table of its own.

**This is consent, not a sandbox.** Compiled code can do whatever the process can. Acceptance governs what Rubrel hands
to a module; only WebAssembly will confine one. The screen and the documentation say so.

### A module that fails does not take the server with it

- Each call of a filter, a listener, an interceptor, a task or an action has a **time limit** set by the core, which a module cannot
  raise, and a panic is recovered.
- Go cannot stop a goroutine. A call out of time is abandoned: its result is ignored and its context is cancelled. A
  module with 8 abandoned calls still running is not called again until some end, so that one stuck module cannot
  exhaust the memory.
- Once a module fails during a request, none of its code runs again in that request.
- A failure is always logged. It is audited at most once a minute for each module and point: a page anyone can load
  must not fill the audit log.

| Mechanism | Limit | When it fails |
| --- | --- | --- |
| Event | 2 s | Nothing: the fact is committed |
| Filter | 250 ms | The value from before this filter is kept |
| Interceptor | 2 s, without the operation itself | **The operation is refused** and rolled back |
| Task | its interval, 10 minutes at most | It runs again at its next time |
| Action | 30 s | The caller gets an error |

An interceptor exists to refuse. Letting the operation through when it breaks would turn a crash into a way around it.

### Changes to ADR 0017

- **`next` takes no argument and gives none.** ADR 0017 passes the operation to `next`. A module could then change it
  after the permissions were checked. An interceptor refuses or wraps; a filter modifies.
- **`next` runs on the caller's goroutine**, whatever the interceptor's: the transaction is used by one goroutine only,
  even when the interceptor is abandoned. An interceptor that returns without calling `next` or refusing is a failure, and it
  cannot hide the error of the operation.
- **Filters and interceptors carry plain values**: texts, numbers, booleans, times and structs of them, checked when
  the point is declared. An abandoned handler then shares no memory with the server.
- **Points are declared in `core/extension/points`**, beside `core/events`, and the services only have function
  options: `core/content` and `core/render` do not depend on the modules.
- **A service is replaced at startup.** Accepting or withdrawing a replacement takes effect at the next start, and the
  screen says so. Two modules that replace the same service stop the server. Naming a winner in the configuration is left for the
  day it is needed.

### Proof

The alerts on ending media rights (ADR 0090) become a core module, without a change of behaviour. It is the least risky
piece of the core that runs on its own.

## Rejected options

- **Accepting a version**: every patch release would stop the module until somebody signs in.
- **Letting an administrator accept part of the list**: see above.
- **A table `extensions`** (Technical.md): one more migration for one document that is read whole.
- **Running abandoned calls in a separate process**: a protocol, a supervisor and a copy of the services, for code the
  site chose to compile. It is what WebAssembly is for.

## Consequences

- Adding a module means building the server: a site lists its modules in `cmd/rubrel/modules.go`. A public package to
  build one's own `main` is not provided yet.
- Not covered, and still to do for F-EXT-01: collections, fields, blocks, routes and admin slots given by modules, and
  migrations of their own. The manifest has no field for them, so none can be promised and ignored.
- A new point in `core/extension/points` is a change of the public API and is reviewed as one.

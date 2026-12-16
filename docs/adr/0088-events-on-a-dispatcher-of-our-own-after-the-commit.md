# 0088. Events are delivered by a dispatcher of our own, after the pgx commit

- Status: Proposed
- Date: 2026-12-16
- Source: ADR 0017 (typed events), ADR 0059 (Laravel Go), `docs/LARAVEL-GO.md`, lane 4; ADR 0012 and 0077

## Context

ADR 0017 puts events on `go.laravel.com/event`, behind our interface. Three facts of v0.3.0 and of Rubrel decide how:

- `event.Dispatch(ctx, …)` finds the listeners through the application carried by `ctx`, and panics without one. Rubrel's handlers receive the request as the server read it, and content is also written by ticks, the importer and tests.
- The framework delays a listener until the commit of its own `database/sql` transactions. Rubrel's writes run in pgx transactions, which it cannot see: inside one, a listener would run at once.
- The content service is built before the application.

## Decision

- **A dispatcher of our own.** `foundation.Events` wraps `event.New(listeners)`: the listeners are given when it is made, and nothing is looked up in `ctx` or in global state. The application's `Options.Listeners` are not used.
- **Declared events.** `core/events` holds `Declare[E](id, doc)`; a malformed or duplicate identifier or payload type stops the process from starting.
- **After the commit, by the caller.** An event is dispatched once the repository has returned from a committed write, never from inside a transaction. A refused or rolled-back write dispatches nothing.
- **A listener fails nothing.** Its error or panic is logged with the event's identifier, and the next listener runs.
- **Content.** One event, `content.changed`, carries `content.Change`. Its listeners run on the writer's goroutine, in this order: page cache purge, search purge, webhook queue. `core/content` keeps its `WithOnChange` function and does not import `core/events`, so that services and renderers do not depend on the framework.

## Consequences

- A process that stops between the commit and the listeners loses the event, as before. A queued listener (lane 7) or an outbox would be needed to close that gap.
- Queued listeners, the generated catalog, filters and interceptors of ADR 0017 are not built.
- The media library, the SEO settings and the bot rules keep their own `OnChange` functions.

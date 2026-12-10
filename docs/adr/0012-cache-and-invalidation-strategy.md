# 0012. Cache and invalidation strategy

- Status: Proposed (Olivier's review)
- Date: 2026-12-10
- Target version: MVP (to be validated by the POC)
- Source: `docs/specs/Technical.md`, `Rendering and themes` and `AI, media and search`; non-functional requirements in `docs/specs/Vision-and-functional.md`

## Context

The targets come from the non-functional requirements:

- cached public pages: p95 under 50 ms on the server;
- uncached public pages: p95 under 200 ms;
- content API reads: p95 under 100 ms for 50 entries.

Valkey is the cache and queue store (ADR 0018). A page depends on many objects: the entry, the entries it includes, terms, menus, global content and media. Publishing any of them must refresh every page that shows it, without flushing the whole cache. Stale content after publishing is a correctness bug, not a performance detail.

## Decision

### Layers

| Layer | What | Where | Invalidation |
| --- | --- | --- | --- |
| HTTP | Public pages and public API responses | CDN and browsers, through `Cache-Control`, `ETag`, `Surrogate-Key` | Tags (CDN purge API when available), otherwise short `s-maxage` |
| Full page | Rendered HTML and Markdown of public pages (`Vary: Accept`) | Valkey | Tags, on publishing |
| Query | Read API results for anonymous and public-token reads | Valkey | Tags |
| Objects | Compiled schemas, capability registry, settings, permission sets | Process memory, plus Valkey for sharing | Version number per object kind |

- **Nothing personal is shared.** Responses for authenticated users (admin, private tokens) are never stored in a shared layer. They carry `Cache-Control: private, no-store` when they contain non-public data.
- **Keys.** A cache key includes the site, the locale, the content negotiation variant (HTML or Markdown), the theme version and the schema version. A deployment or a schema change therefore never serves pages built for the previous version.

### Tags

- **Recording tags.** Rendering records a tag for every object it reads: `entry:<id>`, `collection:<name>` (for lists), `term:<id>`, `menu:<id>`, `global:<name>`, `asset:<id>`. The tags are stored with the cached item. The renderer collects them automatically through the service layer, so a block cannot forget to declare one.
- **Purging.** Publishing, unpublishing, deleting, or changing a term, a menu or a global value emits an event after commit (ADR 0017). The invalidation listener purges:
  - every item tagged with the changed objects;
  - `collection:<name>` for the lists the change affects.
- **Ordering.** The purge happens after the transaction commits, never before. If it ran before, a concurrent request could cache the old version again.
- **Failure.** If Valkey is unreachable, the purge is retried through the queue. Cache writes are skipped while it is down. The site keeps serving from PostgreSQL, slower but correct.

### Stampede and freshness

- **Cache misses.** Only one request per key rebuilds a missing item, using a short Valkey lock. The others wait briefly, or get the stale copy if one exists.
- **Soft expiry.** Items have a soft TTL (stale-while-revalidate) and a hard TTL. A purge always removes the item, whatever its TTL.
- **Scheduled publishing.** It goes through the same event path as manual publishing.

## Rejected options

- **TTL only:** simple, but editors see stale pages after publishing, and short TTLs lose most of the benefit.
- **Flushing the whole cache on every publish:** correct but expensive on large sites. It also causes a stampede after each publish.
- **Caching authenticated admin responses:** the risk of leaking data across users outweighs the gain. The admin is fast enough without it.

## Consequences

- **Tests.**
  - Every renderer path is covered by an integration test that publishes an included object and checks the page changes ("no stale page after publishing").
  - A test checks that no response with a session or private token is stored in a shared layer.
- **Measurements.** Hit rate, purge count and rebuild time are exposed as metrics. The load tests (k6, Harness.md) run with a warm and a cold cache.
- **To validate in the POC:**
  - the cost of recording tags on a page with many includes;
  - the size of tag sets in Valkey;
  - the CDN purge integration on the reference hosting (Clever Cloud).

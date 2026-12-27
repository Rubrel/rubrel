# 0092. Rate limits, migrations and the webhook queue stay Rubrel's on Laravel Go 0.3

- Status: Proposed
- Date: 2026-12-27
- Source: ADR 0059 (Laravel Go, layer by layer, without loss), `docs/LARAVEL-GO.md`, lanes 5, 6 and 7
- Refines: [0018](0018-valkey-for-cache-and-queues.md), [0077](0077-signed-webhooks-and-the-outgoing-request-guard.md), [0083](0083-production-wiring-valkey-object-storage-proxies-and-the-image.md)
- Amends, if accepted: owner decision O1 of 2026-12-15 ("Rubrel keeps its own rollback command on top of the framework's runner")

## Context

ADR 0059 moves Rubrel onto the framework one layer at a time, and keeps ours where a layer would lose a guarantee. Lanes 5 (cache, locks, rate limits), 6 (database, migrations) and 7 (queues) were read in the source of v0.3.0, the version in `go.mod`, and what could decide was run: the figures are in `docs/MEASUREMENTS.md`.

Review is required: rate limits, data migrations and requests sent outside are sensitive zones.

## Decision

None of the three layers moves at v0.3.0. No code of Rubrel changes; a test now fixes what a database in service expects of any runner.

### Lane 5: `core/ratelimit` and the PostgreSQL locks stay

- **Memory.** `cache.MemoryStore` has no bound: it forgets expired entries once a minute. Counting sign-in attempts over 15 minutes, a million addresses hold 250 MB, against a limit of 128 MiB for the process (ADR 0058). Ours stops at 10,000 clients per table.
- **Lockouts and sign-in.** `rate` has no lockout that doubles, and no way to give back one attempt: `Clear` forgets them all, and `Check` followed by `Hit` lets guesses sent together through.
- **Shared counts.** `rate` reads the instance's clock, where ours reads Valkey's, and counts with a read then a compare-and-swap that is tried again when another request wins. One script does it in ours: 68 µs against 138 µs, and 12 against 154 µs when all requests count one client.
- **Locks.** `cache.Lock` ends after a delay, whether the work did or not. Migrations, schema changes and index builds hold a PostgreSQL advisory lock, which ends with the work. Webhook deliveries do have a timed lease, on their row (lane 7).
- **Client.** The framework's Redis client could replace `valkey-go` (4.4 MB of the binary), but reaches a single server or a cluster: `docs/DEPLOYMENT.md` promises Sentinel. It also refuses the `valkey://` addresses operators have set, which a bridge could translate.
- **Rejected: a `cache.Store` of ours over `core/shared`.** It could bound the memory, keep Sentinel and the addresses. What is missing from `rate` itself would remain (clock, compare-and-swap, lockouts, giving back), so `core/ratelimit` would stay beside it: two limiters for one job.
- **What stays in the process:** the limits, the key directory fetches and the replay nonces of `core/botauth` (ADR 0085), and the answers kept by the site search. They are bounded; the nonces refuse when full, and the search forgets everything at a purge: `cache.MemoryStore` does neither. Sharing them between instances would be a new feature, on Valkey directly.

### Lane 6: the migrator stays

- **All or nothing.** Rubrel applies every pending migration in one transaction. The framework commits each one: when the second of two failed, the first stayed. It refuses to run inside a transaction, so a bridge cannot restore this.
- **Rolling deployment.** Its history is a table named `migrations`, and its lock is another one. An old and a new version of Rubrel starting together would not wait for each other, and an old version started again after an upgrade would read a history that is no longer written.
- **No `down`.**
- **One pool looks possible**, through a `db.Driver` of ours over `stdlib.OpenDBFromPool` (pgx); not tried, since it answers none of the points above. No way was found to have the framework join a `pgx.Tx`.
- **Rejected:** all our migrations as a single one of the framework's. That is our runner inside theirs, with two histories.

`core/database/upgrade_test.go` holds the names, the history table and the lock of databases in service, written out by hand. From each version it checks that nothing is applied or recorded twice, that content stays and that `down` still works. A future runner must pass it unchanged.

### Lane 7: `webhook_deliveries` stays the queue

- One row is the job, its log and what the admin shows, written by one statement that also finds the receivers. With the framework's drivers a delivery would be a job and a log line, written apart: its transactions and ours cannot be joined.
- Without Valkey, the framework's queue needs its `jobs` tables. With the Redis driver, deliveries would last only as long as Valkey's own persistence, in a server ADR 0083 lets evict keys.
- **Rejected: a `queue.Driver` of ours over `webhook_deliveries`.** The table, the claim, the log and the sending would stay ours; the framework would only count the attempts and run the loop.
- What the framework does better is not needed yet: it renews a reservation while the job runs. Ours lasts two minutes, for a round of at most two waves of ten seconds.
- Scheduled publishing is already a framework tick, and what is due is read from the entries: a queue adds nothing to it.

## When to look again

At each upgrade of the framework, and in any case when one of these appears: a bound on `cache.MemoryStore`; Sentinel in `config.RedisConnection`; a migrator that accepts a transaction, a table name and a `down`; a way to join a `pgx.Tx`. A feature with many kinds of jobs (renditions, AI calls) also reopens lane 7: it would be new work, with no guarantee to lose.

## Consequences

- The framework stays at what lanes 1 to 4 gave it. Binary, memory and dependencies do not change.
- Two clients of the Redis protocol stay linked: ours, and the framework's, which is not used.
- The "rollback in one command" of `docs/specs/Technical.md` does not exist: `database.MigrateDown` is called by tests only, and reverts everything. This was so before; it needs its own change.

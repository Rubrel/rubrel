# 0101. Personal data, backups, metrics and memory

- Status: Proposed
- Date: 2026-12-30
- Deciders: Olivier, who delegated these choices to the author of the lane; accepting this ADR confirms them
- Target version: v1.0
- Source: Technical.md (Observability, Security, Non-functional requirements), Harness.md (Automated drills)
- Refines: [0024](0024-ai-act-art-50-ai-traceability-per-entry-and-block.md), [0083](0083-production-wiring-valkey-object-storage-proxies-and-the-image.md), [0087](0087-traces-exported-to-the-operators-collector.md)
- Migration: 0026

## Context

Nothing exported or erased a person's data, nothing expired but sessions, no backup had ever been restored in a test,
no version had been upgraded on a database in use, traces had no metrics beside them, and memory after API load on a
full page cache was recorded above its 150 MB target (on macOS; on Linux it was met, with a small margin). These
requirements had no lane.

## Decision

### Personal data

**Erasing is a pseudonym, not a hole.** The account, its tokens, passkeys, sessions, codes and autosaves are deleted.
Where a line must stay (the audit log, the author of content, of a revision, of a file), the identifier is replaced by
one random pseudonym, the same everywhere, and the address in the log is emptied. No table maps it back.

- **The account must be disabled first**: a reversible step before the one that is not, nothing being written under the
  account while it goes, and, since nobody disables their own account, always one administrator left.
- Agents are not people: they cannot be erased. Whether a human or an AI wrote something stays (ADR 0024).
- It takes a new permission, `privacy.manage`, **given to no role**: the technical administrator alone holds it until a
  site decides otherwise. Tokens, agents and MCP can never hold it. It takes a recent proof of identity, no fewer
  rights than the person has, and typing their email. Everyone may export their own data.
- The preview runs the real erasure and rolls it back, so it cannot disagree with it.
- Exports, erasures and purges each leave a line in the log, under the pseudonym.
- API and command line; no admin screen yet.

**The audit log stays append-only, with two doors.** The trigger of the log lets through, for one transaction that says
so, a change of who a line names (never of what was done or when), and the removal of lines older than 30 days. It
guards against our own code and a stolen session. The owner of the database can always do otherwise.

**Retention is set by environment variables**, not in the admin, so that a stolen account cannot shorten the log of what
it did: 365 days for the log and import reports, 30 for webhook deliveries, `0` to keep everything. An hourly task applies
it. `docs/PRIVACY.md` is the inventory, and a test refuses a new column naming a person that it does not know.

### Backups

**Scripts around `pg_dump`, not a command of the server.** `deploy/backup.sh` and `deploy/restore.sh` run on the host:
the image holds neither a shell nor PostgreSQL's tools, and a dump format of our own would be one more to trust. The
backup holds the database, local media, the rows of each table and checksums. A restore only fills an empty database, in one
transaction, then checks rows and files and ends every session. A bucket is backed up by its own versioning.

**Drills run on every pull request**: `make restore-drill` (backup, restore elsewhere, same rows, pages, entries and
search) and `make upgrade-drill` (the previous version creates a site, this one opens it, the `down` scripts bring it back).
They are part of `make contract-check`, so no workflow changes.

### Metrics

**Prometheus text on an address of its own**, off by default (`RUBREL_METRICS_ADDR`). An address other than loopback
needs a token. Request latency by route pattern, page cache, tasks, webhook queue, outgoing calls. **No label comes from
a visitor**: no path, host, address, identifier or free text. Written by a small package rather than a client library:
three metric types and one text format do not pay for the dependency. OTLP metrics can be added from the same registry.

### Memory

**The page cache follows the memory limit** (`GOMEMLIMIT`): three eighths of it, 8 MiB at least and 48 MiB at most, in
place of a fixed 48 MiB. After a burst of requests, a minute of quiet gives the freed memory back to the system. `docs/MEASUREMENTS.md`
holds the numbers.

## Consequences

- A database guard can now be opened by code: only `core/auth/postgres` does, and tests hold both doors to their limits.
- Going back before migration 0026 removes the grants of `privacy.manage`, which the older version does not know.
- A restored backup brings back people erased and tokens revoked since. Both must be done again; `docs/PRIVACY.md` says so.
- Names written in content, files and import reports are not found by an erasure.
- Dumps are not encrypted by the script: the operator's storage does it.
- **Owner decisions**: which roles get `privacy.manage`; the default retentions; an admin screen for both operations.

# 0058. Memory limit of the server and budget of the page cache

- Status: Proposed
- Date: 2026-12-14
- Deciders: Olivier
- Target version: MVP
- Refines: [0012](0012-cache-and-invalidation-strategy.md)

## Context

The specification asks for less than 150 MB of idle memory for the Go binary. `docs/MEASUREMENTS.md`
recorded 157 to 159 MB after a load test and 232 MB once the page cache was full.

Heap profiles of the same test showed:

- the Go runtime lets the heap grow to twice what is live, whatever the machine has;
- the page cache held more than its 64 MiB budget: bodies were counted by length although the allocator
  rounds them up, and the index of pages by tag, one map per tag, was not counted at all;
- every cached HTML hit copied the whole page to put the request's nonce in it (6 GB of the 34 GB
  allocated during the test).

## Decision

- **A default soft memory limit of 128 MiB.** The server sets it at start unless `GOMEMLIMIT` is set, so
  an operator raises it, lowers it or removes it (`GOMEMLIMIT=off`) without a configuration of our own.
  It is soft: past it the collector runs more often, and no allocation fails.
- **A page cache of 48 MiB instead of 64.** The budget now counts what an item takes: the capacity of its
  body, its key, its tags and its bookkeeping.
- **No index by tag.** A purge reads every item. It runs after a write, not on a request for a page, and
  takes about 0.1 ms for 20,000 items.
- **The nonce is written between the parts of the cached page**, which is no longer copied.

## Rejected options

- **64 MiB of cache with a 112 MiB limit:** 143 MB, but with a full cache the collector ran so often that
  the p95 of uncached Markdown pages went from 1.7 ms to 3.7 to 3.9 ms.
- **64 MiB with a 128 MiB limit:** 153 to 154 MB, still over the target.
- **48 MiB of cache with a 112 MiB limit:** 136 MB with a full cache and a p95 of 1.9 ms for uncached
  Markdown (one run). It leaves more margin under the target and less room for live data; Olivier's call.
- **A lower `GOGC`:** 75 left a full cache at 190 MB. It grows with the live heap and bounds nothing.
- **The limit alone, at 96 MiB:** under the target, with markedly slower responses once the cache is full.

## Consequences

- The footprint target is met after the response-time load and with a full cache, and missed when the API
  is then used on that full cache: 176 MB (292 before), because freed memory is kept up to the limit.
  Closing that gap takes a much lower limit, a smaller cache, or returning memory when idle; none is
  decided.
- The cache holds about a quarter fewer pages than the old budget allowed. A site with more pages than
  fit builds them again more often; an uncached page takes a few milliseconds.
- An upload is decoded whole (ADR 0054), hundreds of megabytes at 50 megapixels: the process passes the
  limit meanwhile, whatever its value here. Decoding a 48-megapixel JPEG beside 70 MB of live pages took
  227 ms under the limit against 223 ms without, with 15 collections instead of 3.
- The limit does not make live data smaller. A server whose live heap comes near 128 MiB (a much larger
  site) collects continuously, up to the runtime's cap of half the CPU, and needs
  `GOMEMLIMIT` raised. The measurements do not cover that case.
- A Valkey page cache (ADR 0012) keeps its own index of tags: nothing here changes the interface.

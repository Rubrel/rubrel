# Measurements

The "Measure" step of the POC (`docs/GETTING-STARTED.md`), against the targets of
`docs/specs/Vision-and-functional.md`. Taken on 14 December 2026.

## Summary

| Measure | Target | Measured | Verdict |
| --- | --- | --- | --- |
| Binary size | < 100 MB | 29.0 MB | Met |
| Idle memory at startup, Go binary | < 150 MB | 26 MB | Met |
| Idle memory after load, Go binary | < 150 MB | In a Linux container, after API load on a full page cache: 145 to 153 MB at once, 89 to 90 MB after 3 minutes ("Idle memory on Linux") | Met |
| Idle memory, Node renderer (two processes) | ≤ 128 MB | 88 to 92 MB | Met |
| Content API, 50 entries, p95 | < 100 ms | 7 ms alone, 24 to 29 ms with 10 clients | Met |
| Cached public page, p95 | < 50 ms | under 0.3 ms | Met |
| Uncached public page, p95 | < 200 ms | 1 to 2 ms for an entry, 8 to 21 ms for an index page | Met |

The response times below, and the Node figure above, are from the first measurements (64 MiB page
cache, no memory limit); "Memory" says what changed since.

These are server times on one machine over loopback: no network, TLS or proxy.

## Conditions

- Apple M5 Pro (15 cores), 48 GB, macOS 27.2.1. Other builds and tests ran on the machine (load
  average 2 to 8), so take the tails (p99) with caution.
- Go 1.27.5, Node 26.13.1, PostgreSQL 18.7 in a container on the same machine, k6 2.4.0.
- One collection of 10,000 published entries, each with 6 headings and 24 paragraphs (8.8 kB of HTML).
  A list of 50 entries from the API weighs 490 kB.
- The demo theme, with its React engine (the default) and its templ engine.
- The binary of `make build`, with the renderer pool fix of the `fix/render-pool-deadlock` branch.

## Response times

Milliseconds, p50 / p95 / p99. "Uncached" is the first request for a page, so it is built then. No
request failed.

| Request | Clients | React | templ |
| --- | --- | --- | --- |
| Entry, uncached | 1 | 0.89 / 0.99 / 1.2 | 0.74 / 0.92 / 1.1 |
| Entry, uncached | 10 | 1.5 / 2.0 / 2.9 | 1.3 / 1.8 / 2.9 |
| Entry as Markdown, uncached | 10 | 1.2 / 1.6 / 2.0 | 1.2 / 1.6 / 1.9 |
| Index page, uncached | 1 | 7.6 / 8.8 / 9.2 | 6.5 / 7.8 / 8.2 |
| Index page, uncached | 10 | 13 / 20 / 24 | 12 / 18 / 24 |
| Entry, cached | 1 | 0.05 / 0.06 / 0.10 | 0.05 / 0.06 / 0.09 |
| Entry, cached | 10 | 0.15 / 0.22 / 0.30 | 0.15 / 0.22 / 0.29 |
| Entry as Markdown, cached | 10 | 0.15 / 0.21 / 0.27 | 0.15 / 0.21 / 0.27 |
| API, list of 50 entries | 1 | 6.6 / 7.4 / 9.3 | 6.6 / 7.4 / 8.9 |
| API, list of 50 entries | 10 | 14 / 29 / 110 | 13 / 24 / 48 |

The sitemap of the 10,000 entries takes 60 to 90 ms to build and under 0.3 ms from the cache. An index
page costs more than an entry because it counts and sorts the collection.

## Under overload (React engine)

The renderer pool accepts two renders in flight and 256 queued (ADR 0039). Past that, a request for an
**uncached** page is answered at once with `503`, `Retry-After: 5` and a short "try again in a moment"
page. Cached and stale pages, Markdown and the API are not affected, and one popular page is rendered
once however many visitors ask for it.

Share of requests refused, 1,000 distinct uncached pages:

| Simultaneous clients | 10 | 18 | 30 | 100 |
| --- | --- | --- | --- | --- |
| Former default, queue of 16 | 0% | 0% | 13 to 17% | 23 to 65% |
| Queue of 256, now the default | 0% | 0% | 0% | 0% (p99 19 ms) |

A render takes about a millisecond, so a few hundred queued renders still finish well inside the
one-second deadline, while a crawler or a purge of the cache reaches 30 simultaneous uncached pages
easily: the default was raised from 16 to 256 (ADR 0039).

## Memory

Measured again after [ADR 0058](adr/0058-server-memory-limit-and-page-cache-budget.md): a soft memory
limit of 128 MiB unless `GOMEMLIMIT` is set, a page cache of 48 MiB that counts what its items really
take, and no copy of the page on a cached hit. Same seed and load, React engine, two runs of each binary,
alternated. Resident size of the Go binary in MB, 180 s after the load:

| State | Before | After |
| --- | --- | --- |
| After the response-time load | 141.5 and 142.0 | 138.9 and 140.3 |
| After reading all 10,000 pages as HTML and Markdown (full cache) | 243.6 and 244.5 | 143.8 and 144.5 |
| Then 10 clients on the API, lists of 50 entries, for 20 s (one run) | 292.2 | 175.7 |

- The gain is on a full cache. Before it fills, the difference is within the variation between runs:
  the unchanged binary gave 141 to 147 MB over three runs that day. The first measurements, on the same
  day but an earlier build, gave 157 to 159 MB, and 232 MB with a full cache.
- What each change bought on a full cache: the three changes to the cache and to the writing of a page
  took it from 244 to 212.5 MB (one run); the limit and the 48 MiB cache took it to 144 MB. The index
  of pages by tag held 8.6 MB. The copy of the page on each hit was 6 GB of the 34 GB allocated during a
  run: work for the collector rather than resident memory.
- **The target is still missed once the API is used with a full cache.** About 60 MB is then live, and the
  runtime keeps the memory it freed, up to the limit: the resident size settles at the limit plus the
  binary's own pages, and stays there 180 s later. With `GOMEMLIMIT=112MiB` it was 153 MB (one run, 30 s
  after the load), so a lower default alone does not close the gap.
- Before that, the margin is 5 MB, on this workload. A larger live heap (a much larger site, many uploads) would
  pass the target: the limit is soft, and the collector then only runs more often.
- Response times did not move beyond the variation between runs, and no request failed. p95 before and
  after: uncached Markdown with a full cache 1.7 to 1.8 ms and 1.7 ms; API, 10 clients, 21 to 26 ms and
  17 ms; 100 clients on uncached pages 27 to 39 ms and 27 to 37 ms. With a full cache: cached pages and
  Markdown, 10 clients, 0.21 ms for both; API, 17 to 25 ms before and 18 to 26 ms after.
- The price is a smaller cache: about a quarter fewer pages stay in it.
- The templ engine was not measured again. The Node renderer is unchanged, at 92 to 97 MB.

## Laravel Go (16 December 2026)

Before and after step 1 of [ADR 0059](adr/0059-adopt-laravel-go-now.md): the base is `feat/wave-six-integration`
(`fbe546f`), the other binary adds Laravel Go v0.3.0.

| Binary | Before | After | Target |
| --- | --- | --- | --- |
| `make build` (admin inside) | 53.9 MB | 82.5 MB | < 100 MB |
| Release flags of the Dockerfile (`-trimpath -s -w`, `CGO_ENABLED=0`) | 38.3 MB | 57.9 MB | < 100 MB |

Resident size of the Go binary in MB (release flags), two runs of each, alternated, on one database of 10,000
published entries (`harness/load/seed.py`), React engine, read **30 s** after each load (the figures above wait
180 s, so compare within this table only). Load: every page once as HTML and Markdown with 10 clients, then 10
clients on lists of 50 entries for 20 s (every request answered 200).

| State | Before | After | Target |
| --- | --- | --- | --- |
| Idle, 30 s after start | 34.1 and 34.3 | 42.2 and 42.0 | < 150 |
| After reading all pages (full cache) | 140.0 and 139.5 | 147.5 and 147.1 | < 150 |
| Then the API load on the full cache | 160.8 and 160.0 | 170.6 and 168.5 | < 150 (already missed before) |

The framework costs 7 to 10 MB of resident memory, most of the margin ADR 0058 had left on a full cache. Cached
page throughput and latency did not move beyond the variation between runs.

## Idle memory on Linux (30 December 2026)

The figures above come from macOS, whose resident size keeps pages the process gave back and drops others when
the machine is short of memory. Production is Linux, so these were read in a container (`node:26-alpine`, arm64, 1 GB,
no swap) from `/proc/1/status`. Before is `main` (`c7d84f8`), after is [ADR 0101](adr/0101-personal-data-backups-metrics-and-memory.md).
Same seed of 10,000 entries, same loads (every page as HTML and Markdown, then 10 clients on lists of 50 entries for
20 s, every request answered 200), React engine, two runs of each, alternated. In MB: **resident size, and in brackets the
part that is the process's own** (`RssAnon`); the rest is the binary's file, which the system takes back when it needs to.

| State | Before | After | Target |
| --- | --- | --- | --- |
| Idle, 30 s after start | 44.5 and 45.0 (12) | 45.3 and 44.5 (12) | < 150 |
| 30 s after reading all pages (full cache) | 143.5 and 124.7 (121 and 119) | 154.1 and 143.7 (121 and 120) | |
| 30 s after the API load on the full cache | 148.3 and 136.5 (123 and 122) | 144.9 and 146.2 (123 and 123) | |
| **180 s after it: idle** | 125.7 and 121.9 (103 and 119) | **90.4 and 88.9 (83 and 83)** | < 150 |
| The same with `GOMEMLIMIT=64MiB` (one run) | 76.2 (72) | 63.2 (59) | |

- **On Linux the target was already met** once idle, with 24 to 28 MB to spare; it is now met with 60. The miss recorded
  above (169 to 171 MB) was read on macOS, 30 s after the load.
- Where the memory goes, once idle on a full cache: about 50 MB for the 48 MiB page cache, 12 MB for the server at rest,
  about 20 MB for the rest of the heap. Before the change, 20 to 35 MB more was memory already freed that the
  runtime kept for later.
- **What changed**: after a minute with 60 requests at most, that memory goes back to the system. In the first minutes
  after a load nothing changes, by design: a busy server keeps what it is about to use again.
- **The page cache now follows a lower `GOMEMLIMIT`** (three eighths of it). At the default limit of 128 MiB it stays at 48 MiB
  and this changes nothing. At 64 MiB it goes to 24 MiB, where a cache of 48 left the collector 16 to work in.
- With the templ engine, one run after the change: 153.4 MB (123) 30 s after the load, 86.3 MB (84) once idle.
- Other work ran on the machine: the response times of these runs are not comparable, and are not given.

## Faults found by these measurements

Both are fixed, with regression tests (ADR 0039):

- the renderer pool could deadlock under load: every uncached page then failed until a restart, while
  `/ready` still answered "ok" and the server did not stop on `SIGTERM`;
- every read of a stale page started its own background rebuild, so reading many stale pages filled
  the render queue and visitors of other pages got `503`.

## Site search

F-RECH-02, ADR 0076. The same machine, binary build and database as above (PostgreSQL 18, pgvector
image), the demo theme with its templ engine, `RUBREL_SEARCH_RATE=0`. One collection of 10,000 published
entries of 6 headings and 24 paragraphs, whose words follow a Zipf law over a vocabulary of 6,000 (so a
few words are in every entry and most in a few). Milliseconds, p50 / p95 / p99, 10 seconds a run, no
request failed.

| Request | Clients | API | Page (HTML) |
| --- | --- | --- | --- |
| One word of the corpus, new each time | 1 | 9.9 / 35 / 54 | 12.7 / 35 / 67 |
| One word of the corpus, new each time | 10 | 17.5 / 51 / 80 | 21 / 50 / 91 |
| A word in all 10,000 entries (worst case), new page each time | 1 | 77 / 109 / 123 | |
| A word in all 10,000 entries (worst case), new page each time | 10 | 105 / 151 / 203 | |
| A misspelled word (trigram fallback) | 1 | 9.4 / 22 / 75 | 11.6 / 26 / 44 |
| A misspelled word (trigram fallback) | 10 | 13 / 27 / 47 | 17 / 37 / 49 |
| Same query again, from the service's answer cache | 1 | 0.31 / 0.62 / 1.2 | 1.9 / 6.0 / 13 |
| Same query again, from the service's answer cache | 10 | 0.51 / 1.2 / 2.4 | 3.0 / 9.1 / 17 |

- The tables take 214 MB (the search tables) next to 126 MB for `entries`: the text is kept twice, once
  per entry and once per field. Indexing the 10,000 entries on insert took 28 s.
- "New each time" draws a word at random among the 6,000, so a few repeats are answered from the
  cache, which flatters the figures a little. The worst case varies `limit` and `offset` instead.
- The first version took 330 ms (1 client) for the worst case: it read the title of every match,
  from the large JSONB of the entry, before keeping ten. The title is now read for the ten hits
  only, which is the 77 ms above; the rest is ranking 10,000 documents.
- The p99 of the page is higher than the API's because it also renders the template; the figures
  were taken with other builds running (load average 2 to 8).
- Search is not measured with several collections or locales, with hidden fields (they rank through a
  lateral aggregation of the field rows, slower than the document row), or behind a network.

Reproduce: seed 10,000 entries as above, start the binary, and run k6 with a script that picks a word
at random from the vocabulary for each request and calls `GET /api/v1/search?q=<word>` or
`GET /search?q=<word>` with `Accept: text/html`, with `VUS` set to 1 and 10.

## Not measured

Core Web Vitals (Lighthouse), admin timings, pages with many references, blocks or images, a database
on another host, and several server instances.

## Reproducing

Seed a database (one entry created and published through the API, then copied in SQL), start the built
binary with `RUBREL_THEME_DIR=themes/demo` and `RUBREL_SITE_URL`, and run k6 with this script, with
`VUS`, `URL` and either `ITERATIONS` (one distinct page per request) or `DURATION` set:

```js
import http from "k6/http";
import exec from "k6/execution";

const vus = Number(__ENV.VUS || 10);
const scenario = __ENV.ITERATIONS
  ? { executor: "shared-iterations", vus, iterations: Number(__ENV.ITERATIONS) }
  : { executor: "constant-vus", vus, duration: __ENV.DURATION || "10s" };

export const options = { scenarios: { s: scenario }, summaryTrendStats: ["med", "p(95)", "p(99)"] };

export default function () {
  const n = exec.scenario.iterationInTest + Number(__ENV.FIRST || 1);
  http.get(__ENV.URL.replace("%d", String(n)), { headers: { Accept: __ENV.ACCEPT || "text/html" } });
}
```

For the API, send a token in `Authorization`. Memory is the resident size from `ps`, of the binary and
of its child processes. Check that no request failed before reading a latency: a `404` is fast.

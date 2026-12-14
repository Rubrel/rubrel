# Measurements

The "Measure" step of the POC (`docs/GETTING-STARTED.md`), against the targets of
`docs/specs/Vision-and-functional.md`. Taken on 14 December 2026.

## Summary

| Measure | Target | Measured | Verdict |
| --- | --- | --- | --- |
| Binary size | < 100 MB | 29.0 MB | Met |
| Idle memory at startup, Go binary | < 150 MB | 26 MB | Met |
| Idle memory after load, Go binary | < 150 MB | 157 to 159 MB, 232 MB with a full page cache | **Missed** |
| Idle memory, Node renderer (two processes) | ≤ 128 MB | 88 to 92 MB | Met |
| Content API, 50 entries, p95 | < 100 ms | 7 ms alone, 24 to 29 ms with 10 clients | Met |
| Cached public page, p95 | < 50 ms | under 0.3 ms | Met |
| Uncached public page, p95 | < 200 ms | 1 to 2 ms for an entry, 8 to 21 ms for an index page | Met |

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

The renderer pool accepts two renders in flight and 16 queued (ADR 0039). Past that, a request for an
**uncached** page is answered at once with `503`, `Retry-After: 5` and a short "try again in a moment"
page. Cached and stale pages, Markdown and the API are not affected, and one popular page is rendered
once however many visitors ask for it.

Share of requests refused, 1,000 distinct uncached pages:

| Simultaneous clients | 10 | 18 | 30 | 100 |
| --- | --- | --- | --- | --- |
| Default queue (16) | 0% | 0% | 13 to 17% | 23 to 65% |
| `RUBREL_RENDER_QUEUE=256` | 0% | 0% | 0% | 0% (p99 19 ms) |

The default is too low. A render takes about a millisecond, so a few hundred queued renders still
finish well inside the one-second deadline, while a crawler or a purge of the cache reaches 30
simultaneous uncached pages easily. Raising the default is a change to make under ADR 0039.

## Memory

The page cache holds up to 64 MiB of page bodies (ADR 0012), and the Go runtime lets the heap grow to
about twice what is live. After reading all 10,000 pages as HTML and Markdown, the binary stays at
232 MB. With `GOMEMLIMIT=128MiB` in the environment it stays at 151 MB, with no code change and no
failed request. To meet the target, either give the server a default memory limit or halve the cache.
Neither is decided.

## Faults found by these measurements

Both are fixed in the `fix/render-pool-deadlock` branch, with regression tests:

- the renderer pool could deadlock under load: every uncached page then failed until a restart, while
  `/ready` still answered "ok" and the server did not stop on `SIGTERM`;
- every read of a stale page started its own background rebuild, so reading many stale pages filled
  the render queue and visitors of other pages got `503`.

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

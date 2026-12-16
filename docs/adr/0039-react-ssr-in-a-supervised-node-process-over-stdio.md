# 0039. React SSR in a supervised Node process, over stdio

- Status: Proposed
- Date: 2026-12-11
- Target version: MVP
- Source: `docs/specs/Rendering.md`; implements ADR 0007 ("React SSR requires a Node runtime"); owner decisions of 2026-12-11 (Node, memory budget, hosting deferred)

## Context

ADR 0007 makes React SSR the reference engine and accepts that it needs a Node runtime. Rubrel ships as a single Go binary (binary under 100 MB, idle memory under 150 MB), so Node has to live next to it somehow. Theme code is deployed code: production is immutable and themes cannot be changed from the admin, as Go modules cannot be (ADR 0009). Isolation is therefore defence in depth, not a sandbox for hostile code.

A spike on Node 26.13.1 (December 2026, Apple Silicon, throwaway code) measured:

- Rendering the 200-block page of the editor latency test (`largeDocument(20)`) with the editor's real `renderDocument` and the demo theme: p50 1.1 ms, p95 2.0 ms, 17 kB of HTML. The process held about 145 MB RSS after 350 renders, with the whole editor package in the bundle. The same bundle ran unchanged, at the same speed, under `--permission --allow-fs-read=<bundle folder> --disallow-code-generation-from-strings`.
- React alone with `react-dom/server`: about 39 MB RSS. A process that reads stdin and writes stdout was ready 90 ms after spawn; a round trip took 0.03 ms at p95; a render stuck in an endless loop was killed in 3 ms with `SIGKILL`.
- Under `--permission`, without other `--allow-*` flags: reading outside the allowed folder, writing, spawning a process and outbound `fetch` were all refused (`ERR_ACCESS_DENIED`). So was listening on a Unix socket: a socket protocol needs `--allow-net`, which is still experimental in Node 26 and would also allow outbound calls.
- A child spawned with the default options inherited the whole parent environment (1,046 variables in the test shell, which exposes secrets as variables).
- `--allow-worker` prints a warning that worker threads "could invalidate the permission model".

## Decision

The Rubrel binary starts and supervises a small pool of Node processes. It talks to each one over its stdin and stdout.

- **Program.** Rubrel's renderer (MIT, in this repository) is bundled with the theme's server entry into one self-contained file at build time. No `node_modules` exist at run time. The Go theme module embeds the file, and at startup it is written to a private directory (mode 0700).
- **Command line.** `node --permission --allow-fs-read=<that file> --disallow-code-generation-from-strings <file>`, with an explicit, minimal environment (`NODE_ENV=production`, the locale). No other permission flag is given: no network, no file writes, no child processes, no worker threads, no addons.
- **Protocol.** Newline-delimited JSON. A handshake first (`{"ready":true,"protocol":1,"theme":"demo@0.1.0"}`), then one request at a time per process: `{"id","view"}` in, `{"id","page"}` or `{"id","error"}` out. Standard error carries structured log lines that Go forwards to its logger.
- **Pool.** Processes rather than worker threads, so that a stuck render is killed without `--allow-worker` and a crash takes down one render only. The default is two processes, configurable. A process is recycled after a set number of renders, to bound leaks.
- **Timeouts.** Each render has a deadline: the request context, capped at one second by default. Past it, Go kills the process with `SIGKILL`, starts a new one and returns `ErrTimeout` (ADR 0038). A bounded queue sits in front of the pool (256 waiting renders by default, `RUBREL_RENDER_QUEUE`; raised from 16 on 2026-12-14, when load tests refused 13 to 17% of uncached pages at 30 simultaneous clients and none with 256, p99 19 ms, see `docs/MEASUREMENTS.md`). When it is full, `ErrUnavailable` is returned at once instead of letting requests pile up.
- **Health.** A ping at startup and every ten seconds. Restarts back off exponentially. `/ready` reports "degraded" while no process is healthy. Render count, duration, queue wait, timeouts and restarts are exposed as OpenTelemetry metrics.
- **Node itself** is found through `RUBREL_NODE` or `PATH`. Its major version must match `.nvmrc`; startup fails with a clear message otherwise. Sites whose theme uses templ or headless never start Node.

## Consequences

- A React theme site needs Node on the host. The reference Docker image for React themes includes it; the binary does not embed it (Node adds tens of megabytes that the 100 MB binary budget does not cover).
- **Hosting is deferred** (decided on 2026-12-11): which images run where on the reference hosting is out of scope for now. In this design the renderer is a child process, not a network service, which would need `--allow-net`. Nothing in the `Engine` interface (ADR 0038) or the protocol prevents running it as a separate service later, with its own isolation story, through the same messages over a socket.
- **Memory budget** (decided on 2026-12-11): the "idle memory < 150 MB" target stays, unchanged, for the Go binary alone. The Node renderer has its own budget: idle ≤ 64 MB per process, so ≤ 128 MB for the default pool of two, measured by the render benchmark gate. The spike measured about 39 MB with React alone, and 145 MB with the whole editor in the bundle. The server-only bundle (theme components and the static renderer, no editor code) is what makes the budget reachable.
- The theme's server bundle is built with the project, so a theme change means a new deployment, consistent with immutable production.
- The Node permission model is a guard rail. The Node documentation does not present it as a defence against malicious code. Rubrel does not claim more than that.

## Alternatives considered

| Option | Why not |
| --- | --- |
| Embedded JavaScript engine in Go: goja (MIT, pure Go) or QuickJS on wazero | No Node to install and stronger isolation with wazero, but no JIT. React 19's server renderer expects Web APIs (streams, `TextEncoder`, `MessageChannel`) that would need shims. ADR 0007 also states a Node runtime. Not measured in the spike; worth a timed spike only if the Node requirement blocks hosting |
| v8go (embedded V8 through cgo) | cgo breaks the static single binary and cross-compilation; it adds several tens of megabytes |
| Node as a separate service over HTTP (like imgproxy, ADR 0026) | Needs `--allow-net`, so outbound calls become possible; one more thing to deploy and monitor. Kept as a possible later mode |
| Inertia's SSR server (Technical.md labels the engine "React SSR (Inertia)") | It listens over HTTP, so it needs `--allow-net`; it renders hydrated Inertia page components, while public pages here ship no JavaScript by default; Laravel Go, which would bring Inertia, is not in `go.mod` yet. Inertia stays the admin's choice (ADR 0028) |
| Unix socket between Go and Node | Refused by the permission model without `--allow-net` (spike) |
| Worker threads inside one Node process | Less memory, but needs `--allow-worker`, which Node warns can invalidate the permission model; a crash takes down every render |
| gRPC | Adds a code generator and a dependency on both sides for one message type |
| Deno or Bun instead of Node | Deno's permission system is firmer and both are MIT. Node was kept (owner decision, 2026-12-11): ADR 0007 names Node, the admin toolchain and CI already run Node, and themes are trusted code (ADR 0041), so a firmer boundary does not justify a second JavaScript runtime |

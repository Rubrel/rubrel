# 0083. Production wiring: Valkey, object storage, trusted proxies, lifecycle and the image

- Status: Proposed
- Date: 2026-12-15
- Deciders: Olivier
- Target version: MVP
- Source: `docs/specs/Technical.md` ("Infrastructure", "Non-functional requirements"), lane M of the roadmap
- Refines: [0012](0012-cache-and-invalidation-strategy.md), [0018](0018-valkey-for-cache-and-queues.md), [0049](0049-media-library-uploads-renditions-and-serving.md), [0058](0058-server-memory-limit-and-page-cache-budget.md), [0077](0077-signed-webhooks-and-the-outgoing-request-guard.md)

## Context

One instance worked: the rate limits, the lockouts and the page cache lived in its memory, the media files
on its disk, and it was started by hand. Running two instances behind a load balancer, or in a container
with a read-only file system, broke three things: a client had a budget per instance, a purge on one
instance left the other serving the old page, and files uploaded to one could not be read from the other.
Behind a reverse proxy every client was also the proxy's address, so one visitor's searches used everybody's
budget. Nothing said when an instance could be sent requests, how it stopped, or what was wrong with its
configuration until it failed one variable at a time.

Review is required (sensitive zones): the rate limits and the storage of uploaded files.

## Decision

### Valkey, when `RUBREL_VALKEY_URL` is set

- **One contract, two stores.** `core/ratelimit.Store` (token bucket, attempts in a window, lockouts) and
  `core/render/pagecache.Store` (get, build, purge) each have the in-process implementation and a Valkey
  one. A contract test runs the same cases against both, with a real Valkey, so "identical behaviour" is a
  test result.
- **Atomic, with the server's clock.** Each rate-limit operation is one Lua script; the time is Valkey's
  `TIME`, not an instance's, so instances whose clocks differ agree. The bucket is the generic cell rate
  algorithm in both stores. A rebuilt page is stored by a script that checks the purge counter it read
  before it rendered, so a page rendered while another instance purged is never kept.
- **A Valkey that goes away costs speed, never correctness.** Rate limits fall back to the instance's own
  memory (`ratelimit.Fallback`: counting by instance beats counting nothing, and beats shutting every
  administrator out of the sign-in). The page cache answers "miss" and stores nothing, so pages are rendered
  for every request, never served stale from a cache a purge could not reach. `/ready` reports `valkey` as
  `degraded`, and one warning per 30 seconds is logged. A purge that cannot be sent is retried three times,
  then logged as an error.
- **Valkey that is configured and unreachable at start stops the server.** An operator who asked for shared
  limits does not get per-instance ones by surprise.
- **Tags.** One set of keys per tag; `Purge` reads the set, deletes the pages and counts the purge. The
  page cache needs one Valkey (or a Sentinel setup); cluster mode is not supported (a script touches the
  keys of several tags). Single-flight (one rebuild per page at a time) stays per instance.
- **Sizing.** The 48 MiB budget of [0058](0058-server-memory-limit-and-page-cache-budget.md) is the
  in-process store's; Valkey's own `maxmemory` and `allkeys-lru` bound the shared one. A hit costs one
  round trip to Valkey (about 0.2 ms on a LAN) instead of a map lookup: that is the price of purging all
  instances, and a deployment of one instance should leave the variable unset.
- **What is shared:** the search limit, the sign-in attempts, the MCP limits and lockouts, the page cache.
  Entry locks and scheduled publishing already go through PostgreSQL (row locks that re-check what is due),
  so two instances applying one schedule do it once; they need no lease.

### Trusted proxies: `RUBREL_TRUSTED_PROXIES`

Behind a proxy the address of the connection is the proxy's. One middleware, outermost, replaces
`RemoteAddr` by the client the proxy forwarded, **only when the connection comes from a trusted network**
(addresses and CIDR blocks, named by the operator; there is no "trust private ranges" shortcut).
`X-Forwarded-For` is read from its right: each trusted proxy appended the address it received from, so the
first entry that is not a trusted proxy is the client; what the client wrote to the left is never read. An
entry that cannot be parsed, or a zone, makes the middleware keep the connection's address. Every reader
(sign-in limits, MCP, audit, the search limit, which keyed on `RemoteAddr` and so ignored this) gets the
client without a line of its own. `Forwarded` and `X-Real-IP` are not read.

### Object storage

- **A `media.Cache` interface** (`Storage` plus `DeleteAll` of a prefix) is what the public handler and the
  asset removal use; `LocalStorage` is one, `core/media/s3store` the other. `RUBREL_S3_ENDPOINT`,
  `_BUCKET`, `_ACCESS_KEY`, `_SECRET_KEY`, optional `_REGION` and `_PREFIX`. Path-style requests, so it
  works with Cellar, MinIO, Garage and AWS without a wildcard DNS or certificate. Originals and renditions
  both live in the bucket, so every instance reads what another wrote.
- **The server serves the files; the bucket stays private.** Reading an object is a ranged request, so
  video seeks without the whole file crossing the server. The headers that make an uploaded file safe
  ([0049](0049-media-library-uploads-renditions-and-serving.md), [0054](0054-uploads-are-decoded-before-they-are-accepted.md):
  sandboxing CSP, `nosniff`, attachment, renditions re-encoded) are the server's, whatever stores the bytes.
  Presigned URLs are **not** offered: they send the browser to the bucket, whose headers the server does
  not control (a stored PDF or HTML served inline from a bucket origin), and they skip the access rule of
  the address. If bandwidth through the server becomes the cost, add them for non-image files only, with
  `response-content-disposition=attachment`, `response-content-type` forced, a five-minute expiry and an
  ADR.
- **Uploads in progress stay on the local disk** (`RUBREL_MEDIA_DIR/staging`, tus). Several instances need
  either sticky routing of `/api/v1/uploads` or a shared volume for that folder. The finished file is
  copied to the bucket after it has been sniffed and decoded, as before.
- **Checked at start:** a bucket that does not exist, a wrong key or an endpoint with a path stops the
  server with a message that names the variable and never the key. `/ready` reports `storage`.
- **An exception to [0077](0077-signed-webhooks-and-the-outgoing-request-guard.md), stated.** The bucket and
  Valkey are connections to infrastructure the operator names in the environment, like the database, not
  addresses a person or an entry chose, so they do not go through `core/outbound` (which would also refuse
  a MinIO on a private network and cap a response at 1 MiB). They are opened by the libraries
  (`minio-go`, `valkey-go`, Apache-2.0); the source of the repository has no `http.Client`, `net.Dial` or
  `http.Transport` for them, and `TestNoUnguardedOutgoingRequests` is unchanged. The one request the
  server makes to itself, the container health check, is `outbound.Probe`, which reaches loopback and
  nothing else.

### Lifecycle, logs, configuration

- **`/health`** is liveness: it checks nothing but that the process answers, so a database that is down
  does not get every instance restarted in a loop. **`/ready`** is readiness (renderer, Valkey, bucket,
  each `ok`, `degraded` or `down`; 503 only for `down`).
- **Stopping.** On `SIGTERM` the instance first turns `/ready` to 503 and keeps serving for
  `RUBREL_DRAIN_DELAY` (default 0; the image sets 5s), then stops accepting connections and waits for the
  requests in flight up to `RUBREL_SHUTDOWN_TIMEOUT` (default 30s: an upload is one), then closes what is
  left, then the scheduler, the webhook workers and the database.
- **Logs** are structured (`log/slog`): JSON unless stderr is a terminal (`RUBREL_LOG_FORMAT`), level
  `RUBREL_LOG_LEVEL`. One access line per request (method, path without the query, status, bytes, duration,
  request ID; no address, no user agent, no query: they hold personal data and tokens), `RUBREL_ACCESS_LOG=off`
  to stop it. Probes are not logged.
- **Configuration is read whole before anything is opened** (`rubrel serve`, and `rubrel check` which does
  only that) and every mistake is reported at once, by variable, without a secret. Any `RUBREL_*` variable
  may be given as `RUBREL_*_FILE` (Docker and Kubernetes secrets); the variable itself wins.

### The image

- **Two targets**, because only a React theme needs Node and the honest sizes differ: `rubrel` on
  `distroless/static` (binary only), `rubrel-react` on `distroless/nodejs26` (binary and Node 26, which the
  renderer's bundle and permission model are built for; `RUBREL_NODE=/nodejs/bin/node`). Both are non-root
  (65532), have no shell and no package manager, are pinned by digest, and run with a read-only root file
  system: they write to `/data` (a volume) and `/tmp` (the renderer's private copy of its bundle).
- **Health check** is `rubrel health`, the binary itself, since the image has no curl.
- **Build** is the Dockerfile at the root, from the sources: admin (Node), then the Go binary with the
  admin embedded (`CGO_ENABLED=0`, `-trimpath`, version stamped).
- **A compose example** (`deploy/docker-compose.yml`): PostgreSQL with pgvector, the server read-only with
  its secrets in files, Valkey as an optional profile. Not a production recommendation for the database
  (backups and upgrades are the operator's).
- **Supply chain** (release workflow, on tags only): multi-architecture build, SBOM (SPDX) attached to
  the image, Trivy scan (the build fails on a fixed `HIGH` or `CRITICAL`; a separate PR job scans without
  signing), cosign keyless signing of the image digest and of its SBOM through GitHub's OIDC identity.

## Rejected options

- **A sliding-window or fixed-window counter in Valkey for the buckets.** It would behave differently from
  the in-process token bucket at a window boundary; one algorithm in both keeps the contract testable.
- **Instance clocks in the scripts.** Skew between instances would make a limit depend on which one
  counted.
- **A local page cache in front of Valkey** (to keep the 0.3 ms hit): purging it on every instance needs a
  pub/sub invalidation channel and a failure story; deferred until the extra round trip is measured to
  matter.
- **Fail closed when Valkey is down** (refuse requests, or refuse sign-ins): an outage of a cache would
  become an outage of the admin.
- **`X-Forwarded-For` read from its left, or trusted from any private address:** both let a client choose
  its own budget.
- **Presigned redirects by default**, **the AWS SDK** (many modules for the four calls needed),
  **our own SigV4** (a signing implementation is not code to own).
- **One image with Node** (about 60 MB more, and a larger attack surface, for sites that do not use React).

## Consequences

- Two instances behind a load balancer share their limits and their pages, and files uploaded to either are
  served by both. A deployment of one instance changes nothing by default.
- Uploads in progress are per instance until the staging folder is shared (see above).
- The memory limit of [0058](0058-server-memory-limit-and-page-cache-budget.md) still applies per
  instance; `minio-go` holds one 8 MiB part of an upload in memory at a time.
- The binary grows by the two client libraries (see the PR for the measure).
- MinIO (AGPL-3.0) and Valkey run as test servers of the CI job and are never distributed; the harness's
  licence check covers what is linked into the binary.
- Open: OpenTelemetry traces and metrics (lane M's roadmap line) are not part of this change; the access
  log and the `/ready` checks are what exist.

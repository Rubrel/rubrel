# Deploying Rubrel

How to run Rubrel in production: the image, the configuration, several instances, and what is checked.
The decisions are in [ADR 0083](adr/0083-production-wiring-valkey-object-storage-proxies-and-the-image.md).

## The image

```sh
docker build --target rubrel -t rubrel .          # templ, Markdown and headless themes (no Node)
docker build --target rubrel-react -t rubrel:react .   # adds Node 26 for a React theme
```

Both run as user 65532 on a distroless base (no shell), with a read-only root file system. The only
writable places are `/data` (media, and uploads in progress) and `/tmp` (the React renderer's private copy
of its bundle, so give it a `tmpfs`). `deploy/docker-compose.yml` is a complete example with PostgreSQL and
an optional Valkey; `deploy/init-secrets.sh` writes its secrets to files.

Sizes (arm64): `rubrel` 56 MB, `rubrel-react` 306 MB (Node accounts for the difference).

## Configuration

Read whole at start; `rubrel check` reports every mistake at once without starting anything. Any variable
may be given as `NAME_FILE=/path` (Docker and Kubernetes secrets); the variable itself wins.

| Variable | Meaning |
| --- | --- |
| `RUBREL_DATABASE_URL` | PostgreSQL URL (required) |
| `RUBREL_HTTP_ADDR` | listen address (the image: `0.0.0.0:8080`) |
| `RUBREL_SECRET_KEY` | 32 characters or more: seals the secrets of webhooks and of authenticator apps. Administrators are asked for a second factor once this or `RUBREL_PASSKEY_ORIGIN` is set (ADR 0096). Back it up apart from the database |
| `RUBREL_OIDC_ISSUER`, `RUBREL_OIDC_CLIENT_ID`, `RUBREL_OIDC_CLIENT_SECRET` | single sign-on with an OpenID Connect provider (ADR 0097); register `<origin>/admin/` there as the return address. Whoever can change these can enter as anyone linked. The optional ones (name, scopes, roles, account creation) are in the README |
| `RUBREL_VALKEY_URL` | `valkey://[user:password@]host:port[/db]`: shares rate limits, lockouts and the page cache. Unset: in-process. Set and unreachable at start: the server does not start |
| `RUBREL_TRUSTED_PROXIES` | comma-separated addresses or CIDR blocks of your reverse proxies; their `X-Forwarded-For` is believed, read from the right |
| `RUBREL_MEDIA_DIR` | local media folder, and the staging folder of uploads in progress |
| `RUBREL_S3_ENDPOINT`, `RUBREL_S3_BUCKET`, `RUBREL_S3_ACCESS_KEY`, `RUBREL_S3_SECRET_KEY` | store media in an S3-compatible bucket (path-style: Cellar, MinIO, Garage, AWS); `RUBREL_S3_REGION`, `RUBREL_S3_PREFIX` optional. Needs `RUBREL_MEDIA_DIR` for the staging |
| `RUBREL_LOG_FORMAT`, `RUBREL_LOG_LEVEL`, `RUBREL_ACCESS_LOG` | `json` or `text`; `debug`..`error`; `off` to drop the access line |
| `RUBREL_DRAIN_DELAY`, `RUBREL_SHUTDOWN_TIMEOUT` | time `/ready` answers 503 before stopping (image: 5s); time given to requests in flight (30s) |
| `RUBREL_TRACING_ENDPOINT` | base URL of an OpenTelemetry collector (OTLP over HTTP), such as `https://collector.example.org`. Unset: nothing is traced. Goes through the outgoing guard: an internal address or another port than 80 and 443 needs `RUBREL_OUTBOUND_NETWORKS`, `RUBREL_OUTBOUND_PORTS`, which open them to webhooks and imports too (ADR 0087) |

## Probes

- `/health`: liveness. Nothing but "the process answers". The image's `HEALTHCHECK` is `rubrel health`.
- `/ready`: readiness. 503 while draining; otherwise `{"status":"ok"|"degraded", "checks":{...}}` for the
  renderer, Valkey and the bucket. Point the load balancer here.

## Several instances

Put them behind a load balancer, set `RUBREL_VALKEY_URL` and a bucket, and name the proxy in
`RUBREL_TRUSTED_PROXIES`. What stays per instance: uploads in progress (resumable tus uploads: route
`/api/v1/uploads` with sticky sessions, or share the `RUBREL_MEDIA_DIR/staging` volume), and the
single-flight of page rebuilds. Valkey: one server or Sentinel; not cluster mode.

## Supply chain

`make image-check` builds both images, scans them with Trivy (HIGH and CRITICAL with a fix fail), scans
the Dockerfile, and writes an SPDX SBOM per image to `bin/sbom/`; CI runs it on every pull request. On a
version tag, `.github/workflows/release.yml` repeats the gates, pushes multi-architecture images to
`ghcr.io`, and signs each digest with cosign (keyless, GitHub OIDC), attaching the SBOM as a signed
attestation. Verify:

```sh
cosign verify ghcr.io/rubrel/rubrel@sha256:... \
  --certificate-identity-regexp 'https://github.com/Rubrel/rubrel/.github/workflows/release.yml@refs/tags/v.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

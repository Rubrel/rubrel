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
| `GOMEMLIMIT` | soft limit of the Go process, 128 MiB by default (ADR 0058); the page cache takes three eighths of it, 48 MiB at most. The Node renderer is beside it |
| `RUBREL_METRICS_ADDR`, `RUBREL_METRICS_TOKEN` | address of its own for Prometheus metrics, such as `127.0.0.1:9464`, and the token to read them, required off loopback. Unset: no metrics ([MONITORING.md](MONITORING.md)) |
| `RUBREL_AUDIT_RETENTION_DAYS`, `RUBREL_IMPORT_RETENTION_DAYS`, `RUBREL_WEBHOOK_RETENTION_DAYS` | days the audit log (365, at least 30), import reports (365) and webhook deliveries (30) are kept; `0` keeps everything ([PRIVACY.md](PRIVACY.md)) |

Commands on a person's data, run on the server: `rubrel export-person <email>`, and `rubrel erase-person <email>`, which
only says what it would change until `confirm` is added ([PRIVACY.md](PRIVACY.md)).

## Probes

- `/health`: liveness. Nothing but "the process answers". The image's `HEALTHCHECK` is `rubrel health`.
- `/ready`: readiness. 503 while draining; otherwise `{"status":"ok"|"degraded", "checks":{...}}` for the
  renderer, Valkey and the bucket. Point the load balancer here.

## Several instances

Put them behind a load balancer, set `RUBREL_VALKEY_URL` and a bucket, and name the proxy in
`RUBREL_TRUSTED_PROXIES`. What stays per instance: uploads in progress (resumable tus uploads: route
`/api/v1/uploads` with sticky sessions, or share the `RUBREL_MEDIA_DIR/staging` volume), and the
single-flight of page rebuilds. Valkey: one server or Sentinel; not cluster mode.

## Backup and restore

Two scripts, made of PostgreSQL's own tools (ADR 0101). They run on the host, not in the image, which has no shell and
no `pg_dump`. A backup needs no pause of the site.

```sh
# PGHOST, PGUSER, PGDATABASE and PGPASSFILE as for psql; or, with the example compose file:
export RUBREL_PG="docker compose -f deploy/docker-compose.yml exec -T -e PGUSER=rubrel -e PGDATABASE=rubrel db"
RUBREL_MEDIA_DIR=/srv/rubrel/media deploy/backup.sh /srv/backups/2026-12-30
```

The folder holds the database (`database.dump`, PostgreSQL's custom format), the local media files (`media.tar`), the
number of rows of each table, and the sums that tell a damaged copy. A backup that stops half way leaves a `.partial`
folder to remove by hand, never one that looks whole. `pg_dump` must be at least as recent as the server: the one of
its own container always is.

**What to do besides**, since the scripts do not:

- **Every day**, from cron or a systemd timer, then copy the folder to another machine, encrypted: it holds the whole site,
  addresses and token hashes included. Losing at most 15 minutes takes PostgreSQL's continuous archiving (pgBackRest,
  WAL-G or your host's), not these scripts.
- **Media in a bucket**: leave `RUBREL_MEDIA_DIR` out and turn the bucket's versioning on, with a rule that keeps old
  versions as long as your backups. A restored database may name a file deleted since: its old version is there.
- **The secrets** are not in the backup: `RUBREL_SECRET_KEY` (without it, webhook secrets cannot be read back),
  `RUBREL_CURSOR_KEY`, `RUBREL_PREVIEW_KEY`, the database's and the bucket's. Keep them in your secret store.

**To restore**, give an empty database and an empty media folder. Nothing is overwritten: restore beside the site, look,
then point the server at it.

```sh
createdb rubrel_restored        # with PGDATABASE, or the variable inside RUBREL_PG, naming it from here on
RUBREL_MEDIA_DIR=/srv/rubrel/media-restored deploy/restore.sh /srv/backups/2026-12-30
```

The script checks the sums, restores in one transaction, counts the rows of each table, and compares every file of the library
with the sum taken when it was uploaded. It ends every session: people sign in again. Then:

- start the server, which applies the migrations made since the backup;
- **revoke again** the tokens revoked since, and **erase again** the people erased since: the backup knows neither.

`make restore-drill` does all of this on a throwaway site, and compares the pages, entries, files and search of both;
CI runs it on every pull request. It does not test *your* backups: restore one every month.

## Upgrading, and going back

Back up, then start the new version: it applies its migrations in one transaction, before it answers. Instances of
both versions may start together, they wait for each other.

To go back without losing what was written since, stop every instance and run the down script of each migration the older
version does not have, newest first, from the sources of the *newer* version:

```sh
{ echo 'BEGIN;'; cat core/database/migrations/0023_multilingual.down.sql
  echo "DELETE FROM rubrel_migrations WHERE name = '0023_multilingual'; COMMIT;"; } | psql -v ON_ERROR_STOP=1
```

A down script drops what its migration added, with what was put in it. `make upgrade-drill` runs the previous version,
this one, then the previous one again on one database, and CI does so on every pull request.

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

# Monitoring

What to watch in production (ADR 0101). Logs, probes and traces are in [DEPLOYMENT.md](DEPLOYMENT.md); this page is about
numbers. Rubrel sends them nowhere: a Prometheus, or any collector that reads its text format, comes and reads them.

## Turning metrics on

Off by default: nothing is counted and nothing listens.

| Variable | Meaning |
| --- | --- |
| `RUBREL_METRICS_ADDR` | address that serves `GET /metrics` and nothing else, such as `127.0.0.1:9464` |
| `RUBREL_METRICS_TOKEN` | bearer token the reader must send, 32 characters at least. Required unless the address is a loopback one |

The site's own address never answers `/metrics`. The traffic is not encrypted: keep it on a private network, and do not
publish the port. Each instance has its own numbers; read them all.

```yaml
# prometheus.yml
scrape_configs:
  - job_name: rubrel
    authorization: { credentials_file: /run/secrets/rubrel_metrics_token }
    static_configs: [{ targets: ["rubrel-1:9464", "rubrel-2:9464"] }]
rule_files: [prometheus-alerts.yml]
```

## What is counted

| Metric | Labels | What it tells |
| --- | --- | --- |
| `rubrel_http_requests_total` | `method`, `route`, `code` (`2xx` to `5xx`) | Requests, `/health` and `/ready` left out |
| `rubrel_http_request_duration_seconds` | `method`, `route` | Histogram, body included; a bound at 50, 100 and 200 ms, the targets |
| `rubrel_page_cache_lookups_total` | `result`: `hit`, `stale`, `miss` | How often a page is served from the cache |
| `rubrel_page_renders_total`, `rubrel_page_render_failures_total` | | Work of the renderer |
| `rubrel_page_cache_items`, `_bytes`, `_purged_total` | | The cache of the process; items and bytes are 0 when Valkey holds it |
| `rubrel_task_runs_total`, `rubrel_task_seconds_total` | `task`, `result` | Scheduled tasks: publications, rights alerts |
| `rubrel_webhook_deliveries_waiting`, `rubrel_webhook_late_seconds` | | The queue, and how long its oldest delivery has been due |
| `rubrel_outbound_requests_total`, `rubrel_outbound_seconds_total` | `purpose`, `outcome`: `ok`, `error_status`, `failed`, `refused` | Requests sent through the outgoing guard. Those to the media bucket and to Valkey are not in it |
| `rubrel_database_up`, `rubrel_database_connections`, `_max`, `rubrel_database_waits_total` | `state` | PostgreSQL and the pool |
| `rubrel_component_up` | `component` | The checks of `/ready` |
| `rubrel_memory_held_bytes`, `rubrel_memory_live_bytes`, `rubrel_goroutines` | | The Go process, without the Node renderer |
| `rubrel_build_info`, `rubrel_start_time_seconds` | `version` | Which version runs, since when |

**No label comes from a visitor or from the content.** A route is a pattern (`/api/v1/collections/{collection}`), never a
path; a method nobody defined is `other`; an outgoing request says what it is for, never where it goes. There is no
address, name, email, slug or token to find in them.

## Alerts

[`prometheus-alerts.yml`](prometheus-alerts.yml) is an example to start from: the objectives of `docs/specs/Harness.md`
(99.9% for the site, 99.5% for the admin and the API) as error budgets, the latency targets, and the parts that fail
quietly (queue, tasks, renderer, database, outgoing requests). `page` wakes somebody up; `ticket` waits for the morning.

Two limits: a server that is down counts no failure, hence `RubrelDown`, and only a probe from outside sees what
visitors see; and a page's time does not say whether it came from the cache, so the 50 ms target of cached pages has
no alert.

# 0077. Signed webhooks and the outgoing request guard

- Status: Proposed
- Date: 2026-12-15
- Deciders: Olivier
- Target version: MVP
- Source: `docs/specs/Technical.md` ("Signed webhooks", "Outgoing requests"), `docs/specs/Vision-and-functional.md` (API row)
- Refines: [0013](0013-permission-and-token-model.md), [0052](0052-accounts-audit-and-reauthentication.md)

## Context

The MVP scope promises REST, OpenAPI and webhooks. Webhooks are the first feature that makes the server
send a request to an address somebody else typed, which is what server-side request forgery (SSRF) needs:
a site administrator who can point the server at `http://169.254.169.254/` reads the cloud credentials of
the machine. Imports, the MCP client and AI providers will do the same, so the protection cannot belong to
webhooks.

## Decision

### The outgoing guard: `core/outbound`

- **One client.** Every request to an address chosen by a person, an entry or a remote system goes through
  `outbound.Client`. `TestNoUnguardedOutgoingRequests` reads the syntax of every non-test Go file of the
  module and fails on `http.Client`, `http.Transport`, `http.DefaultClient`, the package-level `http.Get`
  and friends, `net.Dial*`, `net.Dialer`, `net.Resolver`, `net.Lookup*`, `tls.Dial`, reverse proxies and
  `net/smtp` outside `core/outbound`. A depguard rule cannot do it (servers use `net/http` everywhere), so
  the test is the rule; the Semgrep rule `go-ssrf` stays as a second net for non-constant URLs.
- **The address is checked where the connection is made.** The guard resolves the name itself, refuses the
  host if any answer is internal, and connects to the address it checked. Nothing is resolved twice, so a
  name that answers differently the second time (DNS rebinding) gains nothing. The socket's own `Control`
  hook checks the address once more. The same path serves redirects, so a redirect to an internal address
  fails like a first request.
- **What is internal.** Loopback, private, link-local and multicast ranges, `0.0.0.0/8`, carrier-grade NAT
  (`100.64.0.0/10`, which holds Alibaba's metadata service), the reserved, documentation and benchmarking
  blocks, broadcast, IPv6 unique-local (`fc00::/7`, which holds AWS's `fd00:ec2::254`), site-local, Teredo,
  6to4 and `::/96`. An IPv4 address mapped in IPv6 is the IPv4 address; the one a NAT64 prefix carries is
  checked as such. The list is written out and tested rather than left to the standard library.
- **Spellings.** A host that only looks like a number (`2130706433`, `0x7f.1`, `0177.0.0.1`, `127.1`) is
  refused before any lookup, because resolvers disagree on it; a zone (`fe80::1%eth0`) is refused.
- **Rules.** Schemes `http` and `https`; ports 80 and 443; no user name or password in the URL; no proxy
  from the environment; no kept connection; a redirect never goes from HTTPS to HTTP; timeouts for the
  connection, the TLS handshake, the headers and the whole exchange; a limit on the bytes of the answer read.
- **The operator widens it, nobody else.** `RUBREL_OUTBOUND_HOSTS` (the only hosts reached),
  `RUBREL_OUTBOUND_PORTS` and `RUBREL_OUTBOUND_NETWORKS` (internal ranges that may be reached, for a receiver
  on the operator's own network). No screen, API or entry can set them.

### Webhooks: `core/webhooks`

- **Definitions** (`webhooks`): a name, a URL, the events asked for, optionally the collections, enabled or
  not, and a signing secret. Events: `entry.created`, `entry.updated`, `entry.published`,
  `entry.unpublished`, `entry.deleted`, `entry.review_requested`, `entry.review_returned`, `media.created`,
  `media.updated`, `media.deleted`, and `webhook.ping` for the test a person asks for. A webhook receives
  nothing it did not ask for; `entry.updated` is every save, so it is opt-in by being one choice among others.
  Archiving what was online is told as `entry.unpublished`.
- **Payloads carry identifiers, not content**: the event, its time, and `{collection, id, slug, locale}`
  (`{id}` for media). A payload cannot apply field rules, drafts or the reader's permissions, so the receiver
  reads content from the API with its own token.
- **Signature.** `Rubrel-Signature: t=<unix seconds>,v1=<hex HMAC-SHA256 of "<t>.<body>" keyed with the
  secret>`. The time is signed with the body. Every attempt is signed again at its own time, with the same
  body and the same `Rubrel-Delivery` header. A receiver rejects a signature more than five minutes old
  (replay of a captured request) and ignores a `Rubrel-Delivery` it already saw (replay within the window).
  `webhooks.Verify` implements it for receivers written in Go.
- **Secrets.** `rbl_whk_` and 32 random bytes, shown once when made or rotated, never read out again (the
  list shows a short prefix), redacted in logs, JSON and formatting. The signature needs the secret itself,
  so it cannot be stored as a hash like a token. It is sealed with AES-256-GCM under a key derived from
  `RUBREL_SECRET_KEY` (32 characters or more). **Without the key, webhooks cannot be created or rotated and
  nothing is sent**; the server never keeps a secret in the clear. *Owner decision*: the alternative is plain
  storage, which makes development easier and the database a place to steal every receiver's secret from.
- **Delivery.** `webhook_deliveries` is the queue and the log: one row per event and webhook, with the body
  fixed when the event happened. A worker started with the server (`webhooks.Dispatcher`) claims due rows
  with `FOR UPDATE SKIP LOCKED` and a lease, sends them through `core/outbound` without holding a
  transaction, and records the status, the duration and a short reason (never the receiver's answer, never
  the URL, which can hold a secret). Success is a 2xx; a redirect is a failure (a receiver that moved says so
  in its settings). Retries after 30 seconds, then four times longer each time up to six hours, with 10 %
  jitter, eight attempts in all (about a day) before the delivery is given up. Finished deliveries are
  forgotten after 30 days. Several instances can run the worker.
- **Administration.** Routes under `/api/v1/admin/webhooks`, served to signed-in people only like the
  accounts' (a bearer token is refused). The permission is `webhooks.manage`, scope all: held by technical
  administrators (unrestricted) and, by the migration, site administrators; never by a token or agent
  (`ForbiddenToTokens`). Creating, changing, rotating and deleting ask for a fresh proof of identity (ADR
  0052). Every change writes an audit line in the same transaction, naming the receiver's host and never its
  URL; refusals are recorded too.
- **Events come from the services.** `content.Change` now names the audit action and whether an entry went
  offline; the media service reports `assets.create`, `.update` and `.delete`. The queue is written after the
  commit, like the cache purge.
- **Screen.** One lazy admin screen: the list, a form, the secret dialog, a test button, the delivery log.

## Consequences

- **A crash between a commit and the queue write loses the event** (it is logged). Strict delivery needs
  the event written in the transaction of the change, which touches the content repository; the queue's
  `Enqueue` is already one statement so that it can move there. Receivers must in any case treat webhooks as
  a nudge to read the API, not as the only source of truth.
- Delivery is at least once: a receiver ignores `Rubrel-Delivery` values it has seen.
- Every future outgoing call (imports, MCP client, AI providers) uses `outbound.Client` under the operator's
  policy and fails the architecture test otherwise. The lane for AI providers decides which hosts to name in
  `RUBREL_OUTBOUND_HOSTS`.
- The queue and the scheduler of Laravel Go will replace the dispatcher's loop (lane N); `Store` and
  `Dispatcher.RunOnce` are the seam.
- A receiver on the operator's own network needs `RUBREL_OUTBOUND_NETWORKS`, and a port other than 80 or
  443 needs `RUBREL_OUTBOUND_PORTS`.
- `harness/golangci.yml` lists `core/webhooks/postgres` among the adapters that may use the database
  driver, like the other stores.

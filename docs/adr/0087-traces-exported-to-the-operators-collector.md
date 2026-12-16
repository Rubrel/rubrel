# 0087. Traces are exported to the operator's collector, through the outgoing guard and filtered

- Status: Proposed
- Date: 2026-12-16
- Deciders: Olivier
- Target version: MVP
- Source: `docs/specs/Technical.md` (Observability); `docs/LARAVEL-GO.md`, lane 3
- Refines: [0059](0059-adopt-laravel-go-now.md), [0077](0077-signed-webhooks-and-the-outgoing-request-guard.md), [0083](0083-production-wiring-valkey-object-storage-proxies-and-the-image.md)

## Context

`Technical.md` asks for OpenTelemetry. Laravel Go records a span per request and per tick, and exports them when configured by `OTEL_*` variables, which Rubrel's closed configuration ignores ([0059](0059-adopt-laravel-go-now.md)). Its exporter opens its own connections, and a request's span records the whole path, preview tokens included. A trace leaves the server: this is data sent outside.

## Decision

1. **Off by default.** `RUBREL_TRACING_ENDPOINT`, the base URL of an OTLP/HTTP collector, is the only setting that turns tracing on. `/v1/traces` is added to it. It takes no user and no query. No header is configurable: a collector that needs a key is reached through one that holds it (an OpenTelemetry Collector beside the server).
2. **Rubrel builds the tracer** and gives it to the framework (`Options.TracerProvider`). Destination, headers, compression, sampler (every request) and resource (`service.name`, version) are set in code, so that `OTEL_*` variables do not decide them.
3. **The outgoing guard carries the export** ([0077](0077-signed-webhooks-and-the-outgoing-request-guard.md)), with the operator's policy unchanged: no redirect, a short timeout, a small answer. A collector on a loopback or private address, or on another port than 80 and 443 (OTLP's usual 4318), is refused at start unless `RUBREL_OUTBOUND_NETWORKS` and `RUBREL_OUTBOUND_PORTS` allow it.
4. **Spans are filtered by an allow list** just before they are sent: method, route, scheme, status code, error type. No path, query, header, client address, event (log lines and errors), status message, link or trace state. A span of the API is named by the pattern the API matched (`GET /api/v1/collections/{collection}`), one of another area by the area (`GET /preview/{path...}`), one of a tick by its name. `/health` and `/ready` are left out.
5. **A visitor's `traceparent` and `tracestate` are dropped** before the framework reads the request: a visitor does not choose the trace, nor what is sampled.
6. **One-shot commands are not traced**: their span would record the text of an error, which may name an email.
7. **The request ID stays Rubrel's.** The framework is given it, as since step 1. Generating it in the framework would put it after the access log and the audit context, which wrap the application because framework middleware cannot see a standard handler's response.

## Consequences

- **Allowing an internal collector widens the guard for every outgoing request**: the networks and ports named are then also open to webhooks, imports and key directories. A separate allowance for the collector alone would be an exception to the guard; it is not taken without a decision.
- Traces show the route and the status, not the URL that was asked. The access log still has the path, and both can be matched by time.
- A trace does not continue from a proxy or a client in front of Rubrel.
- The framework marks no error of a standard handler beyond its status, and database queries of Rubrel's own pool are not spans: that waits for lane 6.
- An export that fails is logged and the spans are dropped.
- `/metrics` is not built.

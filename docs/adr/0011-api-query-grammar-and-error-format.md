# 0011. API query grammar and error format

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP (to be validated by the POC)
- Source: `docs/specs/Technical.md`, `API and integrations`

## Context

Every collection is exposed by the public REST API (`/api/v1`, Huma, ADR 0005), by the MCP server and by the admin. Several things must work the same way everywhere:

- how entries are filtered, sorted, paged and expanded;
- how errors are reported.

Technical.md fixes the principles: a single query grammar, Problem Details errors, and a `v1` that never breaks. The exact syntax has to be settled before the POC: it is a public contract, hard to change once clients depend on it.

## Decision

### One grammar, one parser

The grammar is parsed once into a typed query object by the service layer. REST, MCP and the admin build that object; none of them parses filters on its own.

| Parameter | Form | Rules |
| --- | --- | --- |
| `filter` | JSON object, URL-encoded on REST, a JSON value in MCP | `{"field": {"op": value}}`. Operators: `eq`, `ne`, `in`, `contains`, `gt`, `gte`, `lt`, `lte`, `between`, `near` (vector similarity), `exists`. Combinators: `and`, `or`, `not`. A bare value means `eq`. |
| `fields` | Comma-separated list | Sparse fieldsets; default: every field the caller may read. |
| `sort` | Comma-separated list, `-` prefix for descending | At most 3 keys. Only sortable fields: promoted (indexed) fields and system fields. |
| `include` | Comma-separated relation paths | At most 3 levels deep (`author.avatar`). Each included entry is filtered by the caller's permissions. |
| `resolve` | Comma-separated, `styles` only | Adds `resolved` beside each entry's `data`: the classes, ids and CSS values the theme resolves from its blocks' style attributes (ADR 0042). The stored data is unchanged. 404 when the site has no theme styles. |
| `locale` | BCP 47 tag | Falls back to the default locale only when the collection says so. |
| `page[size]`, `page[after]` | Integer, opaque cursor | Cursor pagination only. Default size 20, maximum 100. |

- **Validation before execution.** Fields, operators and value types are checked against the collection's JSON Schema (ADR 0004). An unknown field, an operator the field type does not support or a value of the wrong type is an error, never silently ignored.
- **Cost limits.** Each request has a bounded cost: at most 20 conditions, 3 sort keys, 3 include levels and 100 entries per page. A filter on a JSONB path that is neither promoted nor covered by the GIN index is refused on large collections, rather than allowed to run a sequential scan.
- **Cursors.** A cursor is opaque, signed and tied to the sort order. It encodes the last sort-key values and the entry ID as the tiebreaker. A tampered or stale cursor is a `400` error.
- **Permissions.** Filters and sort keys on fields the caller cannot read are refused with the same error as unknown fields. This way the response does not reveal that the field exists.
- **SQL.** The typed query object compiles to parameterized SQL only. The query text never contains a user value (harness rule `go-sql-injection`).

### Errors: Problem Details (RFC 9457), identical everywhere

```json
{
  "type": "https://{docs-host}/problems/validation-failed",
  "title": "Validation failed",
  "status": 422,
  "detail": "2 fields are invalid.",
  "instance": "/api/v1/collections/articles/entries",
  "code": "validation_failed",
  "request_id": "01JF3…",
  "errors": [{ "pointer": "/data/title", "code": "required", "detail": "Title is required." }]
}
```

- **Fields.** Responses use `application/problem+json` with the RFC 9457 fields, plus three extensions:
  - `code`: a stable, machine-readable identifier, part of the `v1` contract;
  - `request_id`: the same ID as in the logs and the audit log;
  - `errors`: one entry per invalid field, with a JSON Pointer (RFC 6901).
- **Status codes.** A fixed set:

  | Code | Meaning |
  | --- | --- |
  | 400 | Malformed query |
  | 401 | Not authenticated |
  | 403 | Authenticated but not allowed |
  | 404 | Not found, or not visible to the caller |
  | 409 | Version conflict on save |
  | 413 | Payload too large |
  | 422 | Validation failed |
  | 429 | Rate limited, with `Retry-After` |
  | 500 | Unexpected error, with no detail beyond `request_id` |

- **No leaks.** An entry the caller cannot read returns `404`, not `403`. Errors never contain stack traces, SQL, file paths or other users' data.
- **Same model in MCP.** MCP tool errors carry the same `code`, `detail` and `errors` as structured content. An agent therefore handles a validation error exactly like an API client does.
- **The `type` URL.** It points to the public documentation of each problem, generated from the same catalog as the codes. The host stays a placeholder until the domain is chosen (ADR 0035).

## Rejected options

- **GraphQL as the main API:** it would give a second grammar and a second permission path. It may come later as a module on top of the same service layer.
- **Offset pagination:** it is slow on large collections and unstable when entries are inserted during paging.
- **Free-form filter strings (`title:foo AND …`):** they need a custom parser exposed to the Internet, and are harder to validate and to generate for MCP.
- **A home-made error format:** RFC 9457 is supported by Huma and understood by generic clients.

## Consequences

- **Fuzzing.** The query parser and the cursor decoder are fuzzing targets (Harness.md, nightly).
- **Generated contract.** OpenAPI describes `filter` per collection from its schema. The TypeScript SDK and the MCP tool schemas derive from it. oasdiff protects the `v1` contract, error `code` values included.
- **Contract tests.** Schemathesis checks that no response falls outside the schema and that no `500` appears.
- **To validate in the POC:**
  - the cost limits on a dataset of 100,000 entries (p95 < 100 ms for 50 entries, non-functional requirements);
  - the exact JSON encoding of `filter` in query strings.

# 0095. TypeScript client generated from the OpenAPI document

- Status: Proposed
- Date: 2026-12-27
- Deciders: Olivier
- Target version: v1.0
- Source: `docs/specs/Technical.md` (API); ADR 0005, 0010, 0011, 0013
- Migration: none

## Context

ADR 0005 wants the TypeScript client generated from the OpenAPI document, never written by hand. The generation
must run in `make generate`, without the network, and what ships must be MIT-compatible.

## Decision

**A small generator of our own**, `tools/tsclient`, in Go with the standard library. It writes
`sdk/typescript/src/generated.ts`: the type of each schema, the input and the output of each operation, and a table
of methods and paths. It runs in `go generate` right after the document it reads is written, so
`make generate-check` fails when the client is behind the API.

- Our document uses a small part of OpenAPI: objects, records, arrays, enums of texts, local references, path and
  query parameters, JSON bodies. The generator handles that part and **stops on anything else**, so a new
  construct is a failed gate and not a wrong type.
- `openapi-typescript` with `openapi-fetch` (both MIT) was the alternative. It covers all of OpenAPI, for
  more packages to lock and check in the build and a runtime dependency for every user of the client. If the document outgrows
  the generator, it is the fallback: the package's public face would change little.

**The client** is `sdk/typescript/src/index.ts`: `createClient({ baseUrl, token })` returns one method per operation,
named by its `operationId`, over `fetch`, with **no dependency**. An answer other than a success is a `RubrelError`
that carries the problem of ADR 0011. A path input that is empty, `.` or `..` is refused before sending, since it
would name another address. The token goes in the `Authorization` header only.

**Gate.** `make front-sdk`, part of `front-check`: type check, formatting, and tests against a real HTTP server with
Node's own test runner. TypeScript and Prettier are the admin's, already locked and checked.

## Consequences

- Adding a route or a field to the API updates the client in the same pull request.
- A list that Go may leave empty is typed `Array<T> | null`, as the document says. Tightening it is a change of the
  document, for every client at once.
- The fields of an entry are `Record<string, unknown>`: they belong to each site. Types for a site's own collections
  could be generated from its schema files later.
- Not included: the `View` types that `docs/specs/Rendering.md` (section 4) wants published with the SDK for headless
  front ends. They belong to the theme contract and not to the REST API, so they need their own source.
- **Owner decisions**: the name and owner of the npm package (`@rubrel/client`, marked `private` until then), and when
  to publish it. Nothing is published by this change.

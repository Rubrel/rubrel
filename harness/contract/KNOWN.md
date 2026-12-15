# Known findings of the contract gates

Protected zone, like the rest of `harness/`. A finding is listed here only with its reason, and a gate never
leaves a check out without a line below. Remove a line when the finding is fixed.

## Schemathesis (`make api-contract`, config in `schemathesis.toml`)

The gate is "no response outside the schema, no 5xx" (docs/specs/Harness.md). Checks run: `not_a_server_error`,
`status_code_conformance`, `content_type_conformance`, `response_headers_conformance`,
`response_schema_conformance`, `missing_required_header`.

Fixed when the gate was added: a revision or version number beyond int4 (`schema/revert`, an entry's
`revision`, `autosave`, `revisions/{revision}` and its diff and restore) reached PostgreSQL as an int8 and
answered 500. They are now a stale write (409), an unknown revision (404) or an invalid autosave (422).

Known, not gated:

- **ST202 positive_data_acceptance** (a schema-valid request rejected, 18 operations). The server validates
  more strictly than the document says: an empty handle or slug, a `revision` of `1.0`, a collection `kind`
  without its schema, a `null` schema. A stricter server is safe, a looser document is only less precise.
  Fix: add `minLength`, `pattern`, `minimum` to the request types, which oasdiff sees as a breaking change
  inside v1 once released; to do before v1 is cut, with the owner.
- **ST204 unsupported_method** (28 operations). A method the operation does not declare (`TRACE`, `PATCH` on
  a `GET` path) answers 404 `not_found` ("No such route"), where RFC 9110 asks for 405 with an `Allow`
  header. Nothing is exposed by it. Fix: a 405 in `core/server`'s router; to schedule.
- Stateful links: operations behind a created resource (`publish`, `schedule`, ...) are reached with the
  seeded entry only, the OpenAPI document declares no links between them. The seeded entry covers each once.

## oasdiff (`make api-breaking`, severity levels in `oasdiff-severity.txt`)

- `response-optional-property-added` is a warning, not an error. Huma sets `additionalProperties: false` on
  every object, so oasdiff calls each added optional response field breaking (63 against `main` on the day
  of writing, all of this kind). Growing responses by optional fields is how a v1 API evolves: owner decision
  asked in ADR 0075. Every other check keeps oasdiff's own level.

## benchstat (`make bench-check`)

- Only packages under `core/` except `core/render/react`, whose benchmark needs the demo theme's bundle and is
  already gated by its own render budgets.

## Lighthouse CI (`make site-lighthouse`, `tools/lighthouse/lighthouserc.json`)

Scores of 0.9 or more in performance, accessibility, SEO and best practices, and budgets for LCP, CLS and TBT,
on the four pages `tools/seed-public-site.sh` publishes. Known, not blocking:

- `errors-in-console`: `/favicon.ico` answers 404 (best practices at 0.96, above the threshold). The theme has
  no icon and the page no `<link rel="icon">`: a theme feature to add.
- `robots-txt` cannot run: Lighthouse fetches it through the page and the page's Content-Security-Policy
  refuses (the audit is not applicable, so it does not lower the SEO score). `robots.txt` itself is tested in
  Go (ADR 0051).
- The "agentic browsing" category (`llms-txt`, `ard-schema`) is not asserted: `llms.txt` is served, Lighthouse
  does not find it behind its own rules.

## ZAP baseline (`make nightly-zap`)

No high-risk alert. Medium alerts, listed in the nightly report, not blocking: CSP wildcard directive on
`/admin/`, cross-domain misconfiguration on the theme's stylesheets (CORS `*`), missing
Cross-Origin-Embedder-Policy header. The scan does not sign in: the API and the admin behind the session are
reached by Schemathesis and the matrix, not by ZAP.

## Authorization matrix (`cmd/rubrel/authz_matrix_test.go`, `harness/authz-matrix.txt`)

Covers the 48 operations of the OpenAPI document and the MCP tools of the registry. Not covered: the routes
that are not in the OpenAPI document (sessions, accounts, passkeys, tokens), the media-library upload routes
(tus) and the theme's menus and styles, which need a theme and Node; no asset exists, so a role allowed to
touch one answers 404 and shows as let through.

## Browsers (`admin/e2e/browser-gaps.ts`)

The tests that do not pass in Firefox or WebKit, one line each with its reason. Replay the list with
`make front-browsers`.

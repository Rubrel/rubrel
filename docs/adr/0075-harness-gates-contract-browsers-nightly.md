# 0075. Harness gates: contract, browsers and looks, nightly

- Status: Proposed
- Date: 2026-12-15
- Deciders: Olivier
- Target version: MVP
- Refines: [0010](0010-mit-core-license-compatible-dependencies-only.md), [0013](0013-permission-and-token-model.md), [0016](0016-site-agents-dedicated-role-mandatory-draft-log.md)

## Context

`docs/specs/Harness.md` lists gates that did not exist yet: API contract, API breaking changes,
micro-benchmarks, Firefox and WebKit, visual regression, axe and Lighthouse on the public theme, fuzzing,
load, dynamic testing, simulated failures, flaky tests, the authorization matrix and the requirements
traceability. The harness is a protected zone, and a gate must be green on the code that exists the day it
is added.

## Decision

**Pull request gates** (`make check`, `.github/workflows/ci.yml`):

- `make api-contract`: Schemathesis (MIT) on `api/openapi.json` against the real binary on an empty
  database (`tools/with-site.sh`), with a fixed seed. The gate is the specification's: no response outside
  the schema, no 5xx. Two checks are left out and recorded in `harness/contract/KNOWN.md` with their reason
  (the server is stricter than the document; an undeclared method answers 404, not 405).
- `make api-breaking`: oasdiff (Apache-2.0) against the pull request's base branch. Adding an optional
  response property is a warning, not an error (see Questions).
- `make bench-check`: `go test -bench` on the base and on the tree, benchstat (BSD-3-Clause), a significant
  regression above 10% fails. Four micro-benchmarks were added, the render benchmark keeps its own budgets.
- Firefox and WebKit join Chromium in `admin/playwright.config.ts`. The tests that do not pass there yet are
  listed with their reason in `admin/e2e/browser-gaps.ts`, not skipped in their files (70 of 664 at the time
  of writing, mostly the clipboard permissions and a Firefox crash of the page under axe).
- Visual regression: Playwright screenshots of the admin, light and dark, desktop and phone, more than 0.1%
  of the pixels differing fails. Baselines are drawn by Chromium in the pinned Playwright image on every
  machine (`make front-visual`, `make front-visual-update`).
- The public site of the demo theme, served by the real binary: axe (zero serious or critical violation) and
  Lighthouse CI (Apache-2.0; performance, accessibility, SEO and best practices at 0.9 or more, LCP, CLS and
  TBT budgets).
- The authorization matrix: `cmd/rubrel/authz_matrix_test.go` calls every operation of the OpenAPI document
  and every MCP tool as nobody and as each default role, compares the statuses with
  `harness/authz-matrix.txt` (reviewed by people: a change in who may do what is a diff), and states the
  rules that must hold whatever the file says (anonymous 401, technical administrator never refused, roles
  widen from editor to site administrator, a site agent never publishes, deletes or changes schema).

**Nightly** (`.github/workflows/nightly.yml`, every job a `make nightly-*` target): native fuzzing of every
fuzz target, Schemathesis again with 300 examples and a new seed, load on 100,000 entries and 50,000 media
rows (`harness/load/targets.txt`), the ZAP baseline (high-risk alerts fail), the database outage, every test
three times with no retry, and the reports of the matrix and of the requirements traceability. A failing
blocking job opens an issue.

## Questions for the owner

1. **k6 is AGPL-3.0**, and the specification names it. The harness is never distributed, but only MIT and
   Apache tools were allowed: the load test uses vegeta (MIT). Say if k6 is acceptable as an external tool.
2. **benchstat is BSD-3-Clause** (`golang.org/x/perf`, no MIT or Apache build exists), a licence the
   allowlist already accepts.
3. **oasdiff and `additionalProperties: false`.** Huma closes every object, so oasdiff calls any added
   optional response property breaking. It is a warning here, so that v1 can grow its responses.
4. **Cross-engine gaps** are recorded rather than fixed; some are probable product or test bugs
   ("unexplained", "intermittent" in `browser-gaps.ts`). Firefox and WebKit retry a failed test once.

## Consequences

- A pull request now needs Docker (the throwaway database, the Playwright image) as well as Node and Go.
- Screenshot baselines are binary files in `admin/e2e/__screenshots__`: a design change redraws them and
  the images are reviewed in the pull request.
- Not yet covered, because the product has nothing to test: Valkey, AI provider and external storage
  failures, Trivy, SBOM and signing (they wait for a Dockerfile), WordPress import and manifest fuzzing,
  AI evaluation sets, mutation testing.

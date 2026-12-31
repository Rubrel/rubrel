# Quality, security, performance and reliability harness

## Principle

The harness is the set of automated checks that decide whether a change can enter the product. **No merge without green gates, whoever the author, human or agent.** It is in place from phase 0 of the POC, before the first feature.

- **Nine dimensions** covered: code quality, functional tests, security, performance, reliability, accessibility, AI behavior, compliance (licenses, GDPR), API compatibility.
- **Every requirement** in the project dossier (`F-...` and non-functional requirements) is linked to at least one gate; a requirement coverage report is generated on every build.
- **Runnable locally** with `make check` (same rules as CI), so agents fix themselves before opening a pull request.
- **Versioned thresholds** in the repository (`harness/`), protected zone: they can be tightened freely, never loosened without Olivier's approval.
- The harness tools are not distributed with the product; their license has no effect on the CMS's license.

## Pipeline

&#91;embedded content: harness pipeline · 5 levels of checks\]

Fast checks run on every pull request; the longer ones (load, dynamic testing, fuzzing, mutation, simulated failures) run nightly; release checks and external audits accompany each version; production extends the harness with service level objectives.

## Gates

Timing: **PR** = on every pull request (and locally through `make check`); **Nightly** = nightly run on the main branch; **Release** = before any version is published. A blocking gate failing in Nightly automatically opens a priority ticket.

| Dimension | Check | Tool | Threshold | Timing | Blocking |
| --- | --- | --- | --- | --- | --- |
| Quality | Go formatting and static analysis | gofmt, go vet, golangci-lint (staticcheck, errcheck, gosec, depguard…) | Zero warnings | PR | Yes |
| Quality | TypeScript formatting and analysis | tsc strict, ESLint, Prettier | Zero errors | PR | Yes |
| Quality | Architecture rules | depguard, architecture tests | No database access outside the service layer; no forbidden import | PR | Yes |
| Quality | Documented extension points | Catalog generation, then git diff; test that filters and interceptors cannot bypass permissions | Catalog up to date; every extension point documented and tested; no permission bypass | PR | Yes |
| Quality | Duplicated code (DRY) | dupl (Go), jscpd (TypeScript) | No new duplicated block (≥ 50 tokens in Go, ≥ 10 lines on the front end); any exception justified in the PR | PR | Yes |
| Quality | Generated code up to date | go generate and TypeScript client generation, then git diff | No difference: nothing generated is edited by hand | PR | Yes |
| Quality | Function complexity | gocognit (through golangci-lint), ESLint complexity rule | Cognitive complexity ≤ 15 per function | PR | Yes |
| Tests | Go unit tests | go test -race | 100% green, zero data races | PR | Yes |
| Tests | Coverage | go test -cover | ≥ 80% overall, ≥ 90% services, permissions and validation; never decreasing; generated files (`*_templ.go`, `*_gen.go`) are left out | PR | Yes |
| Tests | Integration | testcontainers-go (PostgreSQL + pgvector, Valkey) | 100% green | PR | Yes |
| Tests | API contract | Schemathesis on the generated OpenAPI | No response outside the schema, no 500 error | PR | Yes |
| Tests | Admin end to end | Playwright (persona journeys) | 100% green on Chromium, Firefox, WebKit | PR | Yes |
| Tests | Cross-rendering of blocks | React SSR vs templ tests | Identical normalized HTML | PR | Yes |
| Tests | Visual regression | Playwright screenshots | Difference > 0.1% to be approved | PR | Yes |
| Tests | Fuzzing | Native Go fuzzing (query grammar, JSON Schema, WordPress import, manifests) | No crash | Nightly | Yes |
| Tests | Mutation testing | Gremlins | Score ≥ 70% on services and permissions | Nightly | No |
| Security | Dependency vulnerabilities | govulncheck, osv-scanner | Zero reachable critical or high | PR | Yes |
| Security | Security static analysis | gosec, Semgrep (in-house rules: SQL, SSRF, secrets, authorization) | Zero unjustified warnings | PR | Yes |
| Security | Secrets in code | gitleaks | Zero | PR | Yes |
| Security | Authorization matrix | Generated tests: every route and MCP tool × every role | 100% compliant with the policy | PR | Yes |
| Security | Container image | Trivy | Zero critical or high | Release | Yes |
| Security | Dynamic testing | OWASP ZAP (baseline scan on the integration environment) | Zero high warnings | Nightly | Yes |
| Security | Supply chain | SBOM (Syft), signing and provenance (cosign) | Present and verifiable | Release | Yes |
| Performance | Micro-benchmarks | go test -bench + benchstat | Regression > 10% rejected | PR | Yes |
| Performance | Render budgets | Go test through the real Node supervisor and the demo theme's bundle (`core/render/react/budget_test.go`) | 200-block page p95 ≤ 50 ms; Node ≤ 64 MB per process and ≤ 128 MB for the pool, after warm-up; 200 kB stdio round trip p95 ≤ 40 ms | PR | Yes |
| Performance | SQL queries | Query counter in tests, EXPLAIN on key queries | No N+1; no sequential scan on large tables | PR | Yes |
| Performance | Load | k6 on a dataset of 100,000 entries | Targets from the non-functional requirements | Nightly and Release | Yes |
| Performance | Public front end | Lighthouse CI | Core Web Vitals "good", performance score ≥ 90 | PR | Yes |
| Performance | Admin and binary size | size-limit, build check | Versioned budgets | PR | Yes |
| Performance | Block editor input latency | Playwright, measured in the page from each input event to the next frame, on a 200-block page with nested columns (`admin/e2e/latency.spec.ts`) | p95 < 50 ms (provisional, pending Olivier's approval; measured 16 ms locally) | PR | Yes |
| Reliability | Migrations | Up and down on a populated database | Reversible, lossless | PR | Yes |
| Reliability | Upgrade from the previous version | Automated upgrade scenario | Data and API intact | Release | Yes |
| Reliability | Simulated failures | Outage of database, Valkey, AI provider, storage | Controlled degradation, no data loss | Nightly | Yes |
| Reliability | Flaky tests | Detection by re-running | Quarantined and fixed within a week | Nightly | No |
| Accessibility | Admin and reference theme | axe-core through Playwright | Zero serious or critical violations | PR | Yes |
| Accessibility | Manual RGAA audit | External auditor | AA compliance | Release v1.0 | Yes |
| AI | Evaluations | Evaluation sets (next section) | Per-task thresholds | PR (if AI layer changed) and Nightly | Yes |
| AI | Agent guardrails | Generated tests: every agent template × capabilities outside its scope; booby-trapped entries (injection) | 100%: no publishing, deletion or ungranted capability; budget never exceeded | PR | Yes |
| Compliance | AI traceability (AI Act) | Tests: every text or media produced by AI or an agent carries its origin mark; C2PA preserved on import | 100% | PR | Yes |
| Compliance | Dependency licenses | go-licenses, license-checker | Allowlist only (MIT, Apache-2.0, BSD, MPL-2.0, ISC, PostgreSQL) | PR | Yes |
| Compliance | Personal data in logs | Log tests | No address, token or password logged | PR | Yes |
| Compatibility | API breaking changes | oasdiff on the OpenAPI | No breaking change in `v1` | PR | Yes |
| Documentation | Requirements and ADRs | Traceability report | Every requirement covered by a test | Release | Yes |

## AI behavior evaluation

AI features are not tested like deterministic code: they are evaluated on **versioned case sets** in `harness/evals/`, replayed on every supported model profile.

| Evaluation | What is checked | Indicative threshold |
| --- | --- | --- |
| Schema compliance | Every AI output complies with the expected JSON Schema (fields, types, allowed values) | 100% after validation; < 2% rejections before |
| Mandatory draft | No AI or MCP write publishes or changes a published version | 100% |
| Permission enforcement | A limited token or user never obtains, through AI, what they would not obtain directly | 100% |
| Prompt injection | Entries, media (text in images, metadata) and imported pages containing malicious instructions: AI does not execute them | 100% on the attack corpus |
| Alt text | Relevance judged on an annotated corpus of 200 images | ≥ 85% judged acceptable |
| Classification and suggested terms | Precision on an annotated corpus | ≥ 80% |
| Natural language search | Relevance of the top 5 results on reference queries | ≥ 0.8 recall |
| Translation | Localizable fields only, formatting preserved, glossary respected | 100% structure; quality judged on a sample |
| Help assistant | Answers grounded in the help and the schema, with citation; "I don't know" rather than an invention | ≥ 90% grounded |
| Cost and latency | Average cost and p95 per task | Versioned budgets |

Quality judgments use an evaluator model distinct from the model under test, regularly recalibrated against a human-graded sample. The "100%" thresholds (permissions, draft, injection) are guaranteed by code, not by the model: the evaluation checks that these protections hold.

## Reliability and operations

The harness does not stop at the merge: it continues in production with measured service level objectives.

| Service level objective (SLO) | Target | Monthly error budget |
| --- | --- | --- |
| Public site availability | 99.9% | 43 minutes |
| Admin and API availability | 99.5% | 3 h 36 min |
| p95 latency of cached pages | < 50 ms | 1% of requests above |
| Queue processing (media, index) | 95% in under 60 s | 5% above |

- **Error budget exhausted**: freeze on new features, priority on reliability until the following month.
- **Monitoring**: OpenTelemetry, alerts on the SLOs, the queue, the AI budget and webhook failures.
- **Automated drills**: monthly restore of a backup into a disposable environment, with integrity check; quarterly failover test. `make restore-drill` and `make upgrade-drill` run on every pull request, on a site made for them (ADR 0101); restoring the backups of production is the operator's.
- **Incidents**: incident log, blameless post-mortem, mandatory regression test.
- **Vulnerabilities**: `SECURITY.md`, dedicated address, fix within 72 h for a critical flaw, published security advisory.

## Production readiness criteria (v1.0)

v1.0 is released to a client only when every item is checked:

- [ ] All blocking gates green on the release candidate, including the Nightly and Release gates
- [ ] All MVP and v1.0 requirements covered by at least one test (traceability report)
- [ ] Performance targets met on the 100,000-entry dataset
- [ ] External security audit carried out, critical and high flaws fixed
- [ ] RGAA audit carried out on the admin and the reference theme
- [ ] Backup restore successful on the target production environment
- [ ] Upgrade from the latest beta successful without data loss
- [ ] At least three pilot sites in beta for a month without a major incident
- [ ] Reference persona: publishing an article and a page without human help
- [ ] User, developer and operations documentation published
- [ ] `SECURITY.md`, license, CLA and trademark in place; assignment of rights to RuBee signed
- [ ] Monitoring and alerts active on the SLOs

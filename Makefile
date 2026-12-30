# Rubrel harness: `make check` runs locally exactly the gates of CI (.github/workflows/ci.yml only calls
# these targets). Thresholds live in harness/ (protected zone), see docs/specs/Harness.md.

SHELL := bash
.SHELLFLAGS := -euo pipefail -c
.DEFAULT_GOAL := check

# Tool versions, checked on 2026-12-10 (proxy.golang.org, GitHub releases).
GOLANGCI_LINT_VERSION := v2.16.0
GOVULNCHECK_VERSION   := v1.10.0
GO_LICENSES_VERSION   := v2.0.1
ACTIONLINT_VERSION    := v1.7.12
GITLEAKS_VERSION      := v8.30.1
OSV_SCANNER_VERSION   := v2.7.1
SEMGREP_VERSION       := 1.189.0
# Contract gates. Licences checked on 2026-12-15: Schemathesis MIT, oasdiff Apache-2.0, benchstat BSD-3-Clause
# (golang.org/x/perf has no tagged release: pinned to a commit).
SCHEMATHESIS_VERSION  := 4.36.1
OASDIFF_VERSION       := v1.45.0
BENCHSTAT_VERSION     := v0.0.0-20261209194708-331cfee220ce
# Browsers and looks (PR) and the nightly scans. Licences checked on 2026-12-15: Playwright, Lighthouse CI and
# ZAP Apache-2.0, vegeta MIT. The Playwright image must carry the version of @playwright/test in
# admin/package.json (its browsers are the ones the tests were written for). k6, which the specification
# names, is AGPL-3.0: vegeta replaces it (ADR 0075).
PLAYWRIGHT_IMAGE      := mcr.microsoft.com/playwright:v1.65.2-noble@sha256:d25b33f3d4d72b7cdc149823ebe8ced8df5d9cd2ceb543cfc92e1bfac071d2e5
ZAP_IMAGE             := ghcr.io/zaproxy/zaproxy:2.17.1@sha256:d0fa70b1d435b883ed66ab97f8b50a5406dc75e9fbaeef80a8884293c8f9437c
VEGETA_VERSION        := v12.13.0
# Supply chain of the image (ADR 0083). Trivy (Apache-2.0) runs from its own image, pinned by digest, and is
# never part of what we ship; checked 2026-12-15.
TRIVY_IMAGE           := aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36
IMAGE_TARGETS         := rubrel rubrel-react

BIN := $(CURDIR)/bin
ADMIN := admin
NPM := npm --prefix $(ADMIN)
LICENSES := $(shell grep -vE '^\s*(\#|$$)' harness/licenses-allowlist.txt | paste -sd, -)
PLAYWRIGHT_INSTALL_FLAGS ?=

.PHONY: build check image-check go-check theme-server front-check sec-check generate generate-check ci-lint pr-check \
        contract-check api-contract api-breaking bench-check drills restore-drill upgrade-drill \
        browsers-check front-browsers front-visual front-visual-update site-check site-a11y site-lighthouse \
        authz-matrix traceability nightly-fuzz nightly-contract nightly-load nightly-zap nightly-failures nightly-flaky \
        sec-secrets sec-deps sec-sast \
        go-build go-test go-lint go-vuln go-licenses \
        front-node front-build front-test front-lint front-format front-dup front-licenses front-size front-a11y \
        front-sdk sdk format tools clean

check: go-check front-check browsers-check sec-check contract-check site-check generate-check ci-lint image-check ## All pull-request gates
	@echo "make check: all gates are green."

# --- Pinned Go tools (one stamp file per version: bumping a version reinstalls the tool) ---

$(BIN)/.golangci-lint-$(GOLANGCI_LINT_VERSION):
	GOBIN=$(BIN) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	@touch $@
$(BIN)/.govulncheck-$(GOVULNCHECK_VERSION):
	GOBIN=$(BIN) go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
	@touch $@
$(BIN)/.go-licenses-$(GO_LICENSES_VERSION):
	GOBIN=$(BIN) go install github.com/google/go-licenses/v2@$(GO_LICENSES_VERSION)
	@touch $@
$(BIN)/.actionlint-$(ACTIONLINT_VERSION):
	GOBIN=$(BIN) go install github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION)
	@touch $@
$(BIN)/.gitleaks-$(GITLEAKS_VERSION):
	GOBIN=$(BIN) go install github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION)
	@touch $@
$(BIN)/.osv-scanner-$(OSV_SCANNER_VERSION):
	GOBIN=$(BIN) go install github.com/google/osv-scanner/v2/cmd/osv-scanner@$(OSV_SCANNER_VERSION)
	@touch $@
# Semgrep is a Python tool (LGPL-2.1, harness only, never distributed): pinned in its own virtualenv.
SEMGREP := $(BIN)/semgrep-$(SEMGREP_VERSION)/bin/semgrep
$(SEMGREP):
	python3 -m venv $(BIN)/semgrep-$(SEMGREP_VERSION)
	$(BIN)/semgrep-$(SEMGREP_VERSION)/bin/pip install --quiet semgrep==$(SEMGREP_VERSION)

$(BIN)/.oasdiff-$(OASDIFF_VERSION):
	GOBIN=$(BIN) go install github.com/oasdiff/oasdiff@$(OASDIFF_VERSION)
	@touch $@
$(BIN)/.benchstat-$(BENCHSTAT_VERSION):
	GOBIN=$(BIN) go install golang.org/x/perf/cmd/benchstat@$(BENCHSTAT_VERSION)
	@touch $@
# Schemathesis is a Python tool (MIT, harness only, never distributed): pinned in its own virtualenv.
SCHEMATHESIS := $(BIN)/schemathesis-$(SCHEMATHESIS_VERSION)/bin/st
$(SCHEMATHESIS):
	python3 -m venv $(BIN)/schemathesis-$(SCHEMATHESIS_VERSION)
	$(BIN)/schemathesis-$(SCHEMATHESIS_VERSION)/bin/pip install --quiet schemathesis==$(SCHEMATHESIS_VERSION)

tools: $(BIN)/.golangci-lint-$(GOLANGCI_LINT_VERSION) $(BIN)/.govulncheck-$(GOVULNCHECK_VERSION) \
       $(BIN)/.go-licenses-$(GO_LICENSES_VERSION) $(BIN)/.actionlint-$(ACTIONLINT_VERSION) \
       $(BIN)/.gitleaks-$(GITLEAKS_VERSION) $(BIN)/.osv-scanner-$(OSV_SCANNER_VERSION) $(SEMGREP) \
       $(BIN)/.oasdiff-$(OASDIFF_VERSION) $(BIN)/.benchstat-$(BENCHSTAT_VERSION) $(SCHEMATHESIS)

# --- Go ---

go-check: go-build theme-server go-test go-lint go-vuln go-licenses

go-build:
	go build ./...

# Tests run once, with the race detector and coverage; tools/covercheck then applies harness/coverage.txt.
go-test:
	go test -race -covermode=atomic -coverprofile=coverage.out ./...
	go run ./tools/covercheck -profile coverage.out -config harness/coverage.txt

go-lint: $(BIN)/.golangci-lint-$(GOLANGCI_LINT_VERSION)
	$(BIN)/golangci-lint run --config harness/golangci.yml ./...

go-vuln: $(BIN)/.govulncheck-$(GOVULNCHECK_VERSION)
	$(BIN)/govulncheck ./...

go-licenses: $(BIN)/.go-licenses-$(GO_LICENSES_VERSION)
	$(BIN)/go-licenses check ./... --allowed_licenses=$(LICENSES)

# The demo theme's server bundle for the React renderer (ADR 0039); the Go tests run it under Node.
theme-server: $(ADMIN)/node_modules/.package-lock.json
	$(NPM) run build:server

# --- Front (admin) ---

front-check: front-build front-test front-lint front-format front-dup front-licenses front-size front-a11y front-sdk

front-node:
	@want="$$(cat .nvmrc)"; have="$$(node -p 'process.versions.node.split(".")[0]')"; \
	if [[ "$$have" != "$$want" ]]; then \
	  echo "Expected Node $$want (.nvmrc), found Node $$have: use the same version as CI." >&2; exit 1; fi

$(ADMIN)/node_modules/.package-lock.json: $(ADMIN)/package-lock.json | front-node
	$(NPM) ci

front-build: $(ADMIN)/node_modules/.package-lock.json
	$(NPM) run build
	$(NPM) run build:server

front-test: $(ADMIN)/node_modules/.package-lock.json
	$(NPM) run test

front-lint: $(ADMIN)/node_modules/.package-lock.json
	$(NPM) run lint

front-format: $(ADMIN)/node_modules/.package-lock.json ## Prettier (harness/prettier.json)
	$(NPM) run format:check

format: $(ADMIN)/node_modules/.package-lock.json ## Rewrite admin files with Prettier
	$(NPM) run format

front-dup: $(ADMIN)/node_modules/.package-lock.json
	$(NPM) run dup

front-licenses: $(ADMIN)/node_modules/.package-lock.json
	$(NPM) run licenses

# Size budgets of the built admin (admin/.size-limit.json, protected zone).
front-size: front-build
	$(NPM) run size

front-a11y: front-build
	cd $(ADMIN) && npx playwright install $(PLAYWRIGHT_INSTALL_FLAGS) chromium
	# Chromium only: Firefox and WebKit run in the browsers job (their own image).
	cd $(ADMIN) && npx playwright test --project=chromium

# The TypeScript client of the API (sdk/typescript, ADR 0095): types, formatting and tests. It has no
# dependency, so it borrows the admin's tools. `make generate` writes src/generated.ts, `generate-check` checks it.
front-sdk: $(ADMIN)/node_modules/.package-lock.json
	$(ADMIN)/node_modules/.bin/tsc -p sdk/typescript/tsconfig.test.json
	$(ADMIN)/node_modules/.bin/prettier --config harness/prettier.json --check sdk/typescript/src/index.ts sdk/typescript/test "sdk/typescript/*.json"
	node --test "sdk/typescript/test/*.test.ts"

sdk: $(ADMIN)/node_modules/.package-lock.json ## Build the TypeScript client into sdk/typescript/dist
	$(ADMIN)/node_modules/.bin/tsc -p sdk/typescript/tsconfig.json

# The server binary with the admin inside (ADR 0046): the built app is copied where Go embeds it.
build: $(ADMIN)/node_modules/.package-lock.json
	$(NPM) run build
	$(NPM) run build:server
	find core/adminui/dist -mindepth 1 ! -name .gitkeep -delete
	cp -R $(ADMIN)/dist/. core/adminui/dist/
	go build -o $(BIN)/rubrel ./cmd/rubrel

# --- Security ---

sec-check: sec-secrets sec-deps sec-sast

# Secrets: the whole git history (CI checks out with fetch-depth: 0), then the working tree, so that
# uncommitted files are caught locally before they are ever committed. Ignored paths are skipped.
sec-secrets: $(BIN)/.gitleaks-$(GITLEAKS_VERSION)
	$(BIN)/gitleaks git --config harness/gitleaks.toml --redact --no-banner .
	$(BIN)/gitleaks dir --config harness/gitleaks.toml --redact --no-banner .

# Known vulnerabilities in every lockfile (go.mod, admin/package-lock.json), dev tools included.
sec-deps: $(BIN)/.osv-scanner-$(OSV_SCANNER_VERSION)
	$(BIN)/osv-scanner scan source --config harness/osv-scanner.toml -r .

# In-house Semgrep rules only (no registry, no telemetry). Each rule ships with fixtures: --test fails
# if a rule stops matching them, so a rule that matches nothing cannot pass silently.
sec-sast: $(SEMGREP)
	$(SEMGREP) --metrics=off --test harness/semgrep
	$(SEMGREP) scan --metrics=off --config harness/semgrep --exclude harness/semgrep --error --quiet .

# --- The image (ADR 0083) ---

# Builds both images, scans them and their Dockerfile and compose file with Trivy (a HIGH or CRITICAL
# vulnerability that has a fix, or a misconfiguration, fails), and writes an SPDX SBOM of each to
# bin/sbom/. The release workflow publishes them, signed, from a tag only.
image-check:
	mkdir -p $(BIN)/sbom $(BIN)/trivy-cache
	for target in $(IMAGE_TARGETS); do \
	  docker build --target $$target -t rubrel-check:$$target . ; \
	  docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -v $(BIN)/trivy-cache:/root/.cache/ $(TRIVY_IMAGE) \
	    image --no-progress --exit-code 1 --severity HIGH,CRITICAL --ignore-unfixed rubrel-check:$$target ; \
	  docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -v $(BIN)/trivy-cache:/root/.cache/ -v $(BIN)/sbom:/sbom $(TRIVY_IMAGE) \
	    image --no-progress --format spdx-json --output /sbom/$$target.spdx.json rubrel-check:$$target ; \
	done
	docker run --rm -v $(CURDIR):/work:ro -v $(BIN)/trivy-cache:/root/.cache/ $(TRIVY_IMAGE) \
	  fs --scanners misconfig --no-progress --exit-code 1 --severity HIGH,CRITICAL --skip-dirs /work/node_modules,/work/admin/node_modules,/work/deploy/secrets /work

# --- Browsers and looks (PR) ---

browsers-check: front-browsers front-visual

# The admin suite on Firefox and WebKit, and the screenshots, in the pinned Playwright image (any machine).
front-browsers:
	PLAYWRIGHT_IMAGE=$(PLAYWRIGHT_IMAGE) tools/playwright-docker.sh browsers
front-visual:
	PLAYWRIGHT_IMAGE=$(PLAYWRIGHT_IMAGE) tools/playwright-docker.sh visual
front-visual-update: ## Redraw the screenshot baselines, then review the images
	PLAYWRIGHT_IMAGE=$(PLAYWRIGHT_IMAGE) tools/playwright-docker.sh visual-update

# The public site of the demo theme, served by the real binary: axe (zero serious or critical violation) and
# Lighthouse CI (tools/lighthouse). Needs Node 26 on PATH, Docker or RUBREL_SITE_DATABASE_URL.
site-check: site-a11y site-lighthouse

site-a11y: theme-server $(ADMIN)/node_modules/.package-lock.json
	cd $(ADMIN) && npx playwright install $(PLAYWRIGHT_INSTALL_FLAGS) chromium
	RUBREL_SITE_THEME=themes/demo tools/with-site.sh tools/seed-public-site.sh $(NPM) run a11y:public

site-lighthouse: theme-server $(ADMIN)/node_modules/.package-lock.json tools/lighthouse/node_modules/.package-lock.json
	cd $(ADMIN) && npx playwright install $(PLAYWRIGHT_INSTALL_FLAGS) chromium
	RUBREL_SITE_THEME=themes/demo CHROME_PATH="$$(cd $(ADMIN) && node -e 'console.log(require("@playwright/test").chromium.executablePath())')" \
	  tools/with-site.sh tools/seed-public-site.sh tools/lighthouse/run.sh

tools/lighthouse/node_modules/.package-lock.json: tools/lighthouse/package-lock.json | front-node
	npm --prefix tools/lighthouse ci

# --- API contract and benchmarks (harness/contract/, docs/specs/Harness.md) ---

contract-check: api-contract api-breaking bench-check drills

# Schemathesis on api/openapi.json against a real server on an empty database: no response outside the
# schema, no 5xx. Without RUBREL_SITE_DATABASE_URL a throwaway pgvector container is started.
api-contract: $(SCHEMATHESIS)
	SCHEMATHESIS=$(SCHEMATHESIS) tools/with-site.sh tools/api-contract.sh

# oasdiff against the base ref (CONTRACT_BASE_REF, default origin/main): no breaking change in v1.
CONTRACT_BASE_REF ?= origin/main
api-breaking: $(BIN)/.oasdiff-$(OASDIFF_VERSION)
	@if ! git cat-file -e "$(CONTRACT_BASE_REF):api/openapi.json" 2>/dev/null; then \
	  echo "::notice::$(CONTRACT_BASE_REF) has no api/openapi.json: nothing to compare with"; exit 0; fi; \
	git show "$(CONTRACT_BASE_REF):api/openapi.json" >"$(BIN)/openapi.base.json"; \
	$(BIN)/oasdiff breaking "$(BIN)/openapi.base.json" api/openapi.json \
	  --severity-levels harness/contract/oasdiff-severity.txt --fail-on ERR

# go test -bench on the base ref and on this tree, compared by benchstat: no regression over 10%.
bench-check: $(BIN)/.benchstat-$(BENCHSTAT_VERSION)
	BENCHSTAT=$(BIN)/benchstat BENCH_BASE_REF=$(CONTRACT_BASE_REF) tools/bench-gate.sh

# --- Drills (docs/specs/Harness.md, "Automated drills"; ADR 0101) ---

# They run with the contract gates, whose job already has Go, Docker and the whole history.
drills: restore-drill upgrade-drill

# Backs a site up with deploy/backup.sh, restores it elsewhere with deploy/restore.sh and compares both. The files
# stay in a folder of bin/, to look at after a failure.
restore-drill:
	mkdir -p $(BIN); folder="$$(mktemp -d $(BIN)/restore-drill.XXXXXX)"; mkdir "$$folder/media"; \
	RUBREL_SITE_THEME=themes/demo RUBREL_SITE_ENV="RUBREL_RENDER_ENGINE=templ RUBREL_MEDIA_DIR=$$folder/media" \
	  tools/with-site.sh tools/seed-public-site.sh tools/restore-drill.sh "$$folder"

# The previous version (its last tag, or the base branch) creates a site, this one opens it, then back.
upgrade-drill:
	mkdir -p $(BIN); CONTRACT_BASE_REF=$(CONTRACT_BASE_REF) tools/upgrade-drill.sh "$$(mktemp -d $(BIN)/upgrade-drill.XXXXXX)"

# --- Reports and the nightly workflow (.github/workflows/nightly.yml) ---

# Who may do what, by every default role (the gate itself is part of go-test; this writes the detailed table).
authz-matrix:
	RUBREL_AUTHZ_REPORT=$(CURDIR)/authz-matrix-report.md go test ./cmd/rubrel -run TestAuthorizationMatrix -count=1

traceability:
	python3 -I -m unittest discover -s tools -p 'test_traceability.py'
	python3 tools/traceability.py >traceability-report.md

$(BIN)/.vegeta-$(VEGETA_VERSION):
	GOBIN=$(BIN) go install github.com/tsenart/vegeta/v12@$(VEGETA_VERSION)
	@touch $@

FUZZTIME ?= 2m
nightly-fuzz:
	FUZZTIME=$(FUZZTIME) tools/fuzz.sh

# Schemathesis again, with more examples and a seed drawn each night (the seed is printed: replay it with
# `tools/with-site.sh tools/api-contract.sh --seed N`).
nightly-contract: $(SCHEMATHESIS)
	SCHEMATHESIS=$(SCHEMATHESIS) tools/with-site.sh tools/api-contract.sh --max-examples 300 --seed $$RANDOM$$RANDOM

LOAD_ENTRIES ?= 100000
LOAD_ASSETS ?= 50000
nightly-load: $(BIN)/.vegeta-$(VEGETA_VERSION) theme-server
	RUBREL_SITE_THEME=themes/demo SEED_WORKERS=32 VEGETA=$(BIN)/vegeta ENTRIES=$(LOAD_ENTRIES) \
	  tools/with-site.sh bash -c 'python3 harness/load/seed.py $(LOAD_ENTRIES) $(LOAD_ASSETS) && harness/load/run.sh'

nightly-zap: theme-server
	ZAP_IMAGE=$(ZAP_IMAGE) ZAP_REPORT=$(CURDIR)/zap-report.json RUBREL_SITE_THEME=themes/demo \
	  tools/with-site.sh tools/seed-public-site.sh tools/zap.sh

nightly-failures:
	tools/with-site.sh tools/failures.sh

# Every test again, three times, with no retry: a test that fails once in three is flaky (non-blocking).
# front-build: Playwright serves the built admin (admin/dist), and the Go tests run the theme's server bundle.
nightly-flaky: front-build
	tools/flaky.sh

# --- Generated code, workflows, PR ---

generate: theme-server ## Regenerate all generated code (the React goldens need the demo theme bundle)
	go generate ./...
	python3 tools/gen_theme.py

generate-check: theme-server
	tools/check-generated.sh

ci-lint: $(BIN)/.actionlint-$(ACTIONLINT_VERSION)
	$(BIN)/actionlint

pr-check: ## Usage: PR_BODY="$$(cat corps.md)" make pr-check
	tools/check-pr-spec-ref.sh

clean:
	find core/adminui/dist -mindepth 1 ! -name .gitkeep -delete
	rm -rf $(BIN) coverage.out $(ADMIN)/dist $(ADMIN)/test-results $(ADMIN)/playwright-report \
	  tools/lighthouse/node_modules authz-matrix-report.md traceability-report.md zap-report.json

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

BIN := $(CURDIR)/bin
ADMIN := admin
NPM := npm --prefix $(ADMIN)
LICENSES := $(shell grep -vE '^\s*(\#|$$)' harness/licenses-allowlist.txt | paste -sd, -)
PLAYWRIGHT_INSTALL_FLAGS ?=

.PHONY: build check go-check theme-server front-check sec-check generate generate-check ci-lint pr-check \
        sec-secrets sec-deps sec-sast \
        go-build go-test go-lint go-vuln go-licenses \
        front-node front-build front-test front-lint front-format front-dup front-licenses front-size front-a11y \
        format tools clean

check: go-check front-check sec-check generate-check ci-lint ## All pull-request gates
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

tools: $(BIN)/.golangci-lint-$(GOLANGCI_LINT_VERSION) $(BIN)/.govulncheck-$(GOVULNCHECK_VERSION) \
       $(BIN)/.go-licenses-$(GO_LICENSES_VERSION) $(BIN)/.actionlint-$(ACTIONLINT_VERSION) \
       $(BIN)/.gitleaks-$(GITLEAKS_VERSION) $(BIN)/.osv-scanner-$(OSV_SCANNER_VERSION) $(SEMGREP)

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

front-check: front-build front-test front-lint front-format front-dup front-licenses front-size front-a11y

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
	$(NPM) run a11y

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
	rm -rf $(BIN) coverage.out $(ADMIN)/dist $(ADMIN)/test-results $(ADMIN)/playwright-report

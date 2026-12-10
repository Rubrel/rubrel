# Harness Lettrine : `make check` lance localement exactement les portes de la CI (.github/workflows/ci.yml
# n'appelle que ces cibles). Seuils dans harness/ (zone protégée), voir docs/specs/Harness.md.

SHELL := bash
.SHELLFLAGS := -euo pipefail -c
.DEFAULT_GOAL := check

# Versions des outils, vérifiées le 2026-12-10 (proxy.golang.org, releases GitHub).
GOLANGCI_LINT_VERSION := v2.16.0
GOVULNCHECK_VERSION   := v1.10.0
GO_LICENSES_VERSION   := v2.0.1
ACTIONLINT_VERSION    := v1.7.12

BIN := $(CURDIR)/bin
ADMIN := admin
NPM := npm --prefix $(ADMIN)
LICENSES := $(shell grep -vE '^\s*(\#|$$)' harness/licenses-allowlist.txt | paste -sd, -)
PLAYWRIGHT_INSTALL_FLAGS ?=

.PHONY: check go-check front-check generate generate-check ci-lint pr-check \
        go-build go-test go-lint go-vuln go-licenses \
        front-node front-build front-test front-lint front-dup front-licenses front-a11y tools clean

check: go-check front-check generate-check ci-lint ## Toutes les portes (MR)
	@echo "make check : toutes les portes sont vertes."

# --- Outils Go épinglés (un fichier témoin par version : changer la version réinstalle) ---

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

tools: $(BIN)/.golangci-lint-$(GOLANGCI_LINT_VERSION) $(BIN)/.govulncheck-$(GOVULNCHECK_VERSION) \
       $(BIN)/.go-licenses-$(GO_LICENSES_VERSION) $(BIN)/.actionlint-$(ACTIONLINT_VERSION)

# --- Go ---

go-check: go-build go-test go-lint go-vuln go-licenses

go-build:
	go build ./...

go-test:
	go test -race ./...

go-lint: $(BIN)/.golangci-lint-$(GOLANGCI_LINT_VERSION)
	$(BIN)/golangci-lint run --config harness/golangci.yml ./...

go-vuln: $(BIN)/.govulncheck-$(GOVULNCHECK_VERSION)
	$(BIN)/govulncheck ./...

go-licenses: $(BIN)/.go-licenses-$(GO_LICENSES_VERSION)
	$(BIN)/go-licenses check ./... --allowed_licenses=$(LICENSES)

# --- Front (admin) ---

front-check: front-build front-test front-lint front-dup front-licenses front-a11y

front-node:
	@want="$$(cat .nvmrc)"; have="$$(node -p 'process.versions.node.split(".")[0]')"; \
	if [[ "$$have" != "$$want" ]]; then \
	  echo "Node $$want attendu (.nvmrc), Node $$have trouvé : utilisez la même version que la CI." >&2; exit 1; fi

$(ADMIN)/node_modules/.package-lock.json: $(ADMIN)/package-lock.json | front-node
	$(NPM) ci

front-build: $(ADMIN)/node_modules/.package-lock.json
	$(NPM) run build

front-test: $(ADMIN)/node_modules/.package-lock.json
	$(NPM) run test

front-lint: $(ADMIN)/node_modules/.package-lock.json
	$(NPM) run lint

front-dup: $(ADMIN)/node_modules/.package-lock.json
	$(NPM) run dup

front-licenses: $(ADMIN)/node_modules/.package-lock.json
	$(NPM) run licenses

front-a11y: front-build
	cd $(ADMIN) && npx playwright install $(PLAYWRIGHT_INSTALL_FLAGS) chromium
	$(NPM) run a11y

# --- Code généré, workflows, PR ---

generate: ## Régénère tout le code généré
	go generate ./...
	python3 tools/gen_theme.py

generate-check:
	tools/check-generated.sh

ci-lint: $(BIN)/.actionlint-$(ACTIONLINT_VERSION)
	$(BIN)/actionlint

pr-check: ## Usage : PR_BODY="$$(cat corps.md)" make pr-check
	tools/check-pr-spec-ref.sh

clean:
	rm -rf $(BIN) $(ADMIN)/dist $(ADMIN)/test-results $(ADMIN)/playwright-report

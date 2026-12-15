#!/usr/bin/env bash
# Harness gate "Flaky tests" (docs/specs/Harness.md, nightly, not blocking): every test runs three times with no
# retry. A test that passes the pull request gate and fails here is flaky: it is quarantined and fixed within a
# week. Go tests need RUBREL_TEST_DATABASE_URL (they skip without it, and CI=true makes that a failure).
set -uo pipefail

cd "$(dirname "$0")/.." || exit 1
status=0
echo "::group::Go tests, three times"
go test -count=3 ./... || status=1
echo "::endgroup::"
echo "::group::Admin tests on the three engines, three times, no retry"
# shellcheck disable=SC2086 # words on purpose: playwright options
(cd admin && npx playwright install ${PLAYWRIGHT_INSTALL_FLAGS:-} chromium firefox webkit &&
  RUBREL_E2E_PORT="${RUBREL_E2E_PORT:-4173}" npx playwright test --repeat-each=3 --retries=0) || status=1
echo "::endgroup::"
[[ $status -eq 0 ]] || echo "::warning::flaky or failing tests found above: quarantine them and fix them within a week"
exit "$status"

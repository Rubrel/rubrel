#!/usr/bin/env bash
# Runs the Playwright gates that depend on the machine's engines and fonts in the pinned Playwright image, so
# that every machine (a Mac, a Linux laptop, CI) gets the same result:
#   visual          Chromium screenshots of the admin against admin/e2e/__screenshots__/ (fails above 0.1% of
#                   the pixels, docs/specs/Harness.md "Visual regression")
#   visual-update   redraws those baselines: review the images before committing them
#   browsers        the whole admin suite on Firefox and WebKit ("Admin end to end"), minus the tests listed with
#                   their reason in admin/e2e/browser-gaps.ts
# In CI the job already runs in the image (RUBREL_PLAYWRIGHT_NATIVE=1); elsewhere the image is run with Docker.
#
# Usage: PLAYWRIGHT_IMAGE=... tools/playwright-docker.sh visual|visual-update|browsers
set -euo pipefail

cd "$(dirname "$0")/.."
mode="${1:?usage: playwright-docker.sh visual|visual-update|browsers}"
case "$mode" in
  visual) flags="--project=chromium e2e/visual.spec.ts" ;;
  visual-update) flags="--project=chromium e2e/visual.spec.ts --update-snapshots" ;;
  browsers) flags="--project=firefox --project=webkit" ;;
  *) echo "unknown mode $mode" >&2; exit 2 ;;
esac
# shellcheck disable=SC2086 # words on purpose: playwright options
if [[ "${RUBREL_PLAYWRIGHT_NATIVE:-}" == 1 ]]; then
  cd admin
  npm ci --silent && npm run build --silent >/dev/null
  RUBREL_VISUAL=1 npx playwright test $flags
  exit
fi

image="${PLAYWRIGHT_IMAGE:?set PLAYWRIGHT_IMAGE (the Makefile does)}"

# The sources are copied into the container: the host's node_modules hold binaries of another system.
docker run --rm --ipc=host -e CI=1 -e RUBREL_VISUAL=1 -e RUBREL_E2E_PORT=4173 -e FLAGS="$flags" -e MODE="$mode" \
  -v "$PWD":/src "$image" bash -ec '
  mkdir /work && cd /src && tar cf - --exclude=./admin/node_modules --exclude=./admin/dist --exclude=./admin/test-results \
    --exclude=./.git --exclude=./bin --exclude=./tools/lighthouse/node_modules --exclude=./themes/demo/server . | tar xf - -C /work
  cd /work/admin && npm ci --silent && npm run build --silent >/dev/null
  status=0
  npx playwright test $FLAGS --reporter=line || status=$?
  # What a failed comparison leaves (actual and diff images), and the redrawn baselines, go back to the host.
  rm -rf /src/admin/test-results && cp -R test-results /src/admin/test-results 2>/dev/null || true
  [ "$MODE" != visual-update ] || cp -R e2e/__screenshots__ /src/admin/e2e/
  exit $status'

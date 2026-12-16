#!/usr/bin/env bash
# Harness gate "Public front end" (docs/specs/Harness.md): Lighthouse CI on the pages of the demo theme, three
# runs each, against tools/lighthouse/lighthouserc.json. Runs on the site tools/seed-public-site.sh prepares
# (RUBREL_SITE_URL, RUBREL_SITE_PAGES); CHROME_PATH names the Chromium of Playwright.
set -euo pipefail

cd "$(dirname "$0")"
args=()
for page in ${RUBREL_SITE_PAGES:?run through tools/seed-public-site.sh}; do
  args+=(--url "${RUBREL_SITE_URL:?}${page}")
done
# The results of an earlier run must not be asserted again.
rm -rf .lighthouseci
npx lhci collect "${args[@]}"
npx lhci assert --config lighthouserc.json

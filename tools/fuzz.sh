#!/usr/bin/env bash
# Harness gate "Fuzzing" (docs/specs/Harness.md, nightly): runs every native Go fuzz target for FUZZTIME,
# one after the other (go test accepts one -fuzz target per run). A crash leaves its input in the package's
# testdata/fuzz folder: commit it, it then runs as an ordinary test on every pull request.
#
# Usage: FUZZTIME=5m tools/fuzz.sh [PACKAGE_PATTERN]   (default: ./...)
set -euo pipefail

cd "$(dirname "$0")/.."
fuzztime="${FUZZTIME:-30s}"
status=0
count=0
for package in $(go list "${1:-./...}"); do
  for target in $(go test -list '^Fuzz' "$package" 2>/dev/null | grep '^Fuzz' || true); do
    count=$((count + 1))
    echo "::group::fuzz $package $target ($fuzztime)"
    if ! go test "$package" -run '^$' -fuzz "^${target}\$" -fuzztime "$fuzztime"; then
      echo "::error::fuzzing $package $target found a crash (see its testdata/fuzz folder)"
      status=1
    fi
    echo "::endgroup::"
  done
done
echo "fuzzed $count targets"
[[ $count -gt 0 ]] || { echo "::error::no fuzz target found"; exit 1; }
exit "$status"

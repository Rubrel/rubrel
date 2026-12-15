#!/usr/bin/env bash
# Harness gate "Micro-benchmarks": runs `go test -bench` on the base ref and on the working tree, compares
# them with benchstat, and fails on a statistically significant regression of more than 10% (time, bytes or
# allocations per operation). Threshold: docs/specs/Harness.md.
#
# Usage: tools/bench-gate.sh                   (base: $BENCH_BASE_REF, default origin/main)
#        tools/bench-gate.sh compare OLD NEW   (compares two saved benchmark outputs)
# Environment: BENCHSTAT (path of the pinned benchstat; the Makefile sets it), BENCH_COUNT (default 8),
#              BENCH_TIME (default 200ms), BENCH_THRESHOLD (percent, default 10).
set -euo pipefail

cd "$(dirname "$0")/.."
benchstat="${BENCHSTAT:?set BENCHSTAT to the benchstat executable (make bench-check does)}"
threshold="${BENCH_THRESHOLD:-10}"

# benchstat only reports a change as "+N%" when its test finds it significant (p < 0.05), "~" otherwise.
compare() {
  "$benchstat" -format csv "$1" "$2" >"$3"
  "$benchstat" "$1" "$2"
  awk -F, -v limit="$threshold" '
    $1 != "geomean" && $6 ~ /^\+[0-9.]+%$/ { pct = substr($6, 2) + 0; if (pct > limit) { bad = 1; printf "::error::%s regressed by %s (limit %s%%)\n", $1, $6, limit } }
    END { exit bad }' "$3"
}

if [[ "${1:-}" == compare ]]; then
  csv="$(mktemp)"; trap 'rm -f "$csv"' EXIT
  compare "$2" "$3" "$csv"
  exit
fi

base_ref="${BENCH_BASE_REF:-origin/main}"
if ! git rev-parse --verify --quiet "$base_ref^{commit}" >/dev/null; then
  echo "::notice::no $base_ref to compare with: benchmarks not compared"
  exit 0
fi
workdir="$(mktemp -d)"
trap 'git worktree remove --force "$workdir/base" 2>/dev/null || true; rm -rf "$workdir"' EXIT
git worktree add --detach --quiet "$workdir/base" "$base_ref"

run() { # run DIR OUT: the benchmarks of a tree (a package without one prints nothing)
  # shellcheck disable=SC2046 # the package list is words on purpose
  # core/render/react needs the demo theme's built bundle and has its own gate (render budgets).
  (cd "$1" && go test -run '^$' -bench . -benchmem -benchtime "${BENCH_TIME:-200ms}" -count "${BENCH_COUNT:-8}" \
    $(go list ./core/... | grep -v '/core/render/react$') >"$2")
}
run "$workdir/base" "$workdir/old.txt" || { echo "::warning::the base ref does not build its benchmarks: not compared"; exit 0; }
run . "$workdir/new.txt"
compare "$workdir/old.txt" "$workdir/new.txt" "$workdir/result.csv"
echo "No benchmark regressed by more than ${threshold}%."

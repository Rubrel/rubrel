#!/usr/bin/env bash
# Harness gate "Load" (docs/specs/Harness.md, nightly and release): vegeta (MIT) on a site seeded by
# harness/load/seed.py; fails when a scenario of harness/load/targets.txt has an error or a p95 above its limit.
#
# Usage: VEGETA=path ENTRIES=100000 tools/with-site.sh harness/load/run.sh      (RUBREL_SITE_URL and _TOKEN set)
set -euo pipefail

cd "$(dirname "$0")/../.."
vegeta="${VEGETA:?set VEGETA to the vegeta executable}"
entries="${ENTRIES:?set ENTRIES to the number of seeded entries}"
base="${RUBREL_SITE_URL:?run through tools/with-site.sh}"
token="${RUBREL_SITE_TOKEN:?run through tools/with-site.sh}"
workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

status=0
while IFS='|' read -r name request rate seconds limit; do
  [[ "$name" =~ ^[[:space:]]*(#|$) ]] && continue
  name="$(echo "$name" | xargs)"; request="$(echo "$request" | xargs)"
  rate="$(echo "$rate" | xargs)"; seconds="$(echo "$seconds" | xargs)"; limit="$(echo "$limit" | xargs)"
  : >"$workdir/targets.txt"
  count=$((rate * seconds))
  for ((i = 0; i < count; i++)); do
    case "$request" in
      api:*)     printf 'GET %s%s\nAuthorization: Bearer %s\n\n' "$base" "${request#api:}" "$token" >>"$workdir/targets.txt" ;;
      entries:*) printf 'GET %s%s\n\n' "$base" "${request#entries:}" | sed "s/@/$(( (i * 7919) % entries ))/" >>"$workdir/targets.txt" ;;
      warm:*)    printf 'GET %s%s\n\n' "$base" "${request#warm:}" | sed "s/@/$(( i % 50 ))/" >>"$workdir/targets.txt" ;;
    esac
  done
  "$vegeta" attack -targets "$workdir/targets.txt" -rate "$rate" -duration "${seconds}s" -timeout 30s >"$workdir/results.bin"
  "$vegeta" report -type json <"$workdir/results.bin" >"$workdir/report.json"
  verdict="$(python3 - "$workdir/report.json" "$limit" "$name" <<'PY'
import json, sys
report = json.load(open(sys.argv[1]))
p95 = report["latencies"]["95th"] / 1e6
ok = report["success"] == 1.0 and p95 <= float(sys.argv[2])
print(("ok   " if ok else "FAIL ") + f"{sys.argv[3]}: p95 {p95:.1f} ms (limit {sys.argv[2]}), success {report['success'] * 100:.1f}%, "
      f"max {report['latencies']['max'] / 1e6:.0f} ms, {report['requests']} requests")
sys.exit(0 if ok else 1)
PY
)" || status=1
  echo "$verdict"
done <harness/load/targets.txt
exit "$status"

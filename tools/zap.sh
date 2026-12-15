#!/usr/bin/env bash
# Harness gate "Dynamic testing" (docs/specs/Harness.md, nightly): OWASP ZAP baseline scan (spider and passive
# rules) of the public site and the API, run against the site tools/with-site.sh provides. Fails on any alert of
# high risk (riskcode 3) that is not listed with its reason in harness/zap/accepted.txt; the other alerts are
# printed and kept in the report.
#
# Usage: ZAP_IMAGE=ghcr.io/zaproxy/zaproxy:TAG@sha256:... tools/with-site.sh tools/seed-public-site.sh tools/zap.sh
# Environment: ZAP_REPORT (file for the JSON report, default zap-report.json in the current folder).
set -euo pipefail

cd "$(dirname "$0")/.."
image="${ZAP_IMAGE:?set ZAP_IMAGE (the Makefile and the nightly workflow do)}"
base="${RUBREL_SITE_URL:?run through tools/with-site.sh}"
report="${ZAP_REPORT:-zap-report.json}"
workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT
chmod 777 "$workdir" # the image's zap user writes the report here

# The scanner runs in a container: on Linux it shares the host's network, elsewhere it reaches the host by name.
target="$base"
network=(--network host)
if [[ "$(uname -s)" != Linux ]]; then
  target="${base/127.0.0.1/host.docker.internal}"
  network=()
fi

status=0
docker run --rm ${network[@]+"${network[@]}"} -v "$workdir:/zap/wrk:rw" "$image" \
  zap-baseline.py -t "$target" -J report.json -m 2 -I >"$workdir/zap.log" 2>&1 || status=$?
tail -n 40 "$workdir/zap.log"
[[ -s "$workdir/report.json" ]] || { echo "::error::ZAP produced no report (exit $status)"; exit 1; }
cp "$workdir/report.json" "$report"

python3 - "$report" harness/zap/accepted.txt <<'PY'
import json, sys
report = json.load(open(sys.argv[1]))
accepted = {line.split("|")[0].strip() for line in open(sys.argv[2]) if line.strip() and not line.startswith("#")}
high = [(a["pluginid"], a["name"], len(a.get("instances", []))) for site in report["site"] for a in site["alerts"] if a["riskcode"] == "3"]
medium = sum(1 for site in report["site"] for a in site["alerts"] if a["riskcode"] == "2")
unaccepted = [h for h in high if h[0] not in accepted]
print(f"ZAP: {len(high)} high-risk alerts ({len(unaccepted)} not accepted), {medium} medium")
for plugin, name, count in unaccepted:
    print(f"::error::ZAP high-risk alert {plugin} {name} ({count} instances)")
sys.exit(1 if unaccepted else 0)
PY

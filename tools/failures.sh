#!/usr/bin/env bash
# Harness gate "Simulated failures" (docs/specs/Harness.md, nightly): the database goes away while the server
# runs. Controlled degradation means: every request is answered (a 5xx, quickly, never a hang or a dropped
# connection), the process stays up, and once the database is back the server serves again with no data lost.
# Owed: a case for Valkey and one for the S3-compatible storage. Both are now part of the product (ADR 0083), and only
# Go tests cover their outages so far; this script says so at each run. No AI provider is wired yet: the day one
# is, this script must grow a case for it too.
#
# Usage: tools/with-site.sh tools/failures.sh      (needs the database container that with-site.sh starts)
set -euo pipefail

base="${RUBREL_SITE_URL:?run through tools/with-site.sh}"
token="${RUBREL_SITE_TOKEN:?run through tools/with-site.sh}"
container="${RUBREL_SITE_CONTAINER:?the database must be a container started by tools/with-site.sh}"
call() { curl -sS -m "${CALL_TIMEOUT:-15}" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' "$@"; }
code() { call -o /dev/null -w '%{http_code}' "$@" || echo 000; }
fail() { echo "::error::simulated failures: $*"; exit 1; }

call -X POST "$base/api/v1/collections" -o /dev/null -d '{"handle":"notes","name":"Notes","schema":{"type":"object","required":["title"],"properties":{"title":{"type":"string"}}}}'
id="$(call -X POST "$base/api/v1/collections/notes/entries" -d '{"slug":"kept","data":{"title":"Written before the outage"}}' |
  python3 -c 'import json, sys; print(json.load(sys.stdin)["id"])')"
[[ "$(code "$base/api/v1/collections/notes/entries/$id")" == 200 ]] || fail "the entry is not readable before the outage"

echo "database: stopping"
docker stop "$container" >/dev/null
started="$SECONDS"
for request in "GET $base/api/v1/collections/notes/entries/$id" "GET $base/api/v1/collections" "POST $base/api/v1/collections/notes/entries"; do
  status="$(code -X "${request%% *}" "${request#* }" -d '{"slug":"lost","data":{"title":"x"}}')"
  [[ "$status" =~ ^5[0-9][0-9]$ ]] || fail "during the outage ${request%% *} ${request#* } answered $status, want a 5xx"
done
(( SECONDS - started < 30 )) || fail "the server took $((SECONDS - started)) s to answer three requests during the outage"
echo "database: down, every request answered with a 5xx in $((SECONDS - started)) s"

echo "database: starting"
docker start "$container" >/dev/null
for _ in $(seq 1 60); do
  [[ "$(code "$base/api/v1/collections/notes/entries/$id")" == 200 ]] && break
  sleep 1
done
read -r title < <(call "$base/api/v1/collections/notes/entries/$id" | python3 -c 'import json, sys; print(json.load(sys.stdin)["data"]["title"].replace(" ", "_"))')
[[ "$title" == Written_before_the_outage ]] || fail "after the outage the entry reads '$title'"
[[ "$(code -X POST "$base/api/v1/collections/notes/entries" -d '{"slug":"after","data":{"title":"After"}}')" == 201 ]] || fail "writes do not work after the outage"
echo "database: back, data intact, writes work"

for missing in Valkey "the S3-compatible storage"; do echo "::warning::simulated failures: no case for an outage of $missing yet"; done
echo "skipped: no AI provider is part of the product yet"

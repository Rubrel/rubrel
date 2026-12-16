#!/usr/bin/env bash
# Harness gate "API contract": seeds one collection, one entry and one redirect on the running site that
# tools/with-site.sh provides, then runs Schemathesis on api/openapi.json (settings in harness/contract/).
#
# Usage: SCHEMATHESIS=path tools/with-site.sh tools/api-contract.sh [extra schemathesis options]
set -euo pipefail

cd "$(dirname "$0")/.."
schemathesis="${SCHEMATHESIS:?set SCHEMATHESIS to the schemathesis executable (make api-contract does)}"
base="${RUBREL_SITE_URL:?run through tools/with-site.sh}"
token="${RUBREL_SITE_TOKEN:?run through tools/with-site.sh}"

call() { curl -fsS -H "Authorization: Bearer $token" -H 'Content-Type: application/json' "$@"; }
call -X POST "$base/api/v1/collections" -o /dev/null \
  -d '{"handle":"seedposts","name":"Seed posts","schema":{"type":"object","properties":{"title":{"type":"string"}},"required":["title"]}}'
CONTRACT_ENTRY_ID="$(call -X POST "$base/api/v1/collections/seedposts/entries" -d '{"slug":"hello","data":{"title":"Hello"}}' |
  python3 -c 'import json, sys; print(json.load(sys.stdin)["id"])')"
export CONTRACT_ENTRY_ID
call -X POST "$base/api/v1/redirects" -o /dev/null -d '{"from":"/old","to":"/new","status":301}'

exec "$schemathesis" --config-file harness/contract/schemathesis.toml run api/openapi.json --url "$base" \
  -H "Authorization: Bearer $token" "$@"

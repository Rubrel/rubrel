#!/usr/bin/env bash
# Harness gate "API contract": starts the server on an empty database, seeds one collection, one entry
# and one redirect, then runs Schemathesis on api/openapi.json (settings in harness/contract/).
#
# Usage: tools/api-contract.sh [extra schemathesis options]
# Environment:
#   SCHEMATHESIS             path of the pinned schemathesis executable (the Makefile sets it)
#   RUBREL_CONTRACT_DATABASE_URL  an EMPTY throwaway database; unset, a pgvector container is started
#   RUBREL_CONTRACT_PORT     port of the server (default: a free one)
set -euo pipefail

cd "$(dirname "$0")/.."
schemathesis="${SCHEMATHESIS:?set SCHEMATHESIS to the schemathesis executable (make api-contract does)}"
workdir="$(mktemp -d)"
server_pid="" container=""
cleanup() {
  [[ -z "$server_pid" ]] || kill "$server_pid" 2>/dev/null || true
  [[ -z "$container" ]] || docker rm -f "$container" >/dev/null 2>&1 || true
  rm -rf "$workdir"
}
trap cleanup EXIT

free_port() { python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])'; }

if [[ -z "${RUBREL_CONTRACT_DATABASE_URL:-}" ]]; then
  pg_port="$(free_port)"
  container="rubrel-contract-pg-$$"
  docker run -d --name "$container" -e POSTGRES_HOST_AUTH_METHOD=trust -e POSTGRES_DB=rubrel \
    -p "127.0.0.1:${pg_port}:5432" pgvector/pgvector:pg18 >/dev/null
  RUBREL_CONTRACT_DATABASE_URL="postgres://postgres@127.0.0.1:${pg_port}/rubrel?sslmode=disable"
  for _ in $(seq 1 60); do
    docker exec "$container" pg_isready -U postgres -d rubrel >/dev/null 2>&1 && break
    sleep 1
  done
fi
port="${RUBREL_CONTRACT_PORT:-$(free_port)}"
base="http://127.0.0.1:${port}"
export RUBREL_DATABASE_URL="$RUBREL_CONTRACT_DATABASE_URL"

go build -o "$workdir/rubrel" ./cmd/rubrel
# The token goes to a shell variable and to a header, never to the output.
token="$("$workdir/rubrel" admin admin@example.com 2>/dev/null | tail -1)"
[[ -n "$token" ]] || { echo "::error::could not create the administrator" >&2; exit 1; }

mkdir "$workdir/media"
RUBREL_HTTP_ADDR="127.0.0.1:${port}" RUBREL_CURSOR_KEY=contract-gate-cursor-key RUBREL_MEDIA_DIR="$workdir/media" \
  RUBREL_MCP=on "$workdir/rubrel" >"$workdir/server.log" 2>&1 &
server_pid=$!
for _ in $(seq 1 60); do
  curl -fs -o /dev/null -H "Authorization: Bearer $token" "$base/api/v1/collections" && break
  kill -0 "$server_pid" 2>/dev/null || { cat "$workdir/server.log" >&2; exit 1; }
  sleep 1
done

call() { curl -fsS -H "Authorization: Bearer $token" -H 'Content-Type: application/json' "$@"; }
call -X POST "$base/api/v1/collections" -o /dev/null \
  -d '{"handle":"seedposts","name":"Seed posts","schema":{"type":"object","properties":{"title":{"type":"string"}},"required":["title"]}}'
CONTRACT_ENTRY_ID="$(call -X POST "$base/api/v1/collections/seedposts/entries" -d '{"slug":"hello","data":{"title":"Hello"}}' |
  python3 -c 'import json, sys; print(json.load(sys.stdin)["id"])')"
export CONTRACT_ENTRY_ID
call -X POST "$base/api/v1/redirects" -o /dev/null -d '{"from":"/old","to":"/new","status":301}'

status=0
"$schemathesis" --config-file harness/contract/schemathesis.toml run api/openapi.json --url "$base" \
  -H "Authorization: Bearer $token" "$@" 2>&1 | sed "s/$token/[token]/g" || status=${PIPESTATUS[0]}
if [[ $status -ne 0 ]]; then
  echo "--- server log (errors) ---" >&2
  grep -E "ERROR|panic" "$workdir/server.log" | tail -20 >&2 || true
fi
exit "$status"

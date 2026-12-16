#!/usr/bin/env bash
# Runs a command against a real Rubrel server on an empty database, then stops everything. Used by the
# gates that need a running site: API contract, public-site accessibility, Lighthouse, and the nightly
# load and ZAP scans.
#
# Usage: tools/with-site.sh COMMAND [ARGUMENT...]
# The command gets RUBREL_SITE_URL (http://127.0.0.1:PORT), RUBREL_SITE_TOKEN (an administrator's API token:
# never print it) and RUBREL_SITE_CONTAINER (the database container this script started, empty otherwise). Environment:
#   RUBREL_SITE_DATABASE_URL  an EMPTY throwaway database; unset, a pgvector container is started
#   RUBREL_SITE_PORT          port of the server (default: a free one)
#   RUBREL_SITE_THEME         a theme folder (needs `make theme-server` and Node on PATH), default: none
#   RUBREL_SITE_ENV           extra NAME=value pairs for the server, space separated
set -euo pipefail

cd "$(dirname "$0")/.."
workdir="$(mktemp -d)"
server_pid="" container=""
cleanup() {
  [[ -z "$server_pid" ]] || kill "$server_pid" 2>/dev/null || true
  [[ -z "$container" ]] || docker rm -f "$container" >/dev/null 2>&1 || true
  rm -rf "$workdir"
}
trap cleanup EXIT

free_port() { python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])'; }

if [[ -z "${RUBREL_SITE_DATABASE_URL:-}" ]]; then
  pg_port="$(free_port)"
  container="rubrel-site-pg-$$"
  docker run -d --name "$container" -e POSTGRES_HOST_AUTH_METHOD=trust -e POSTGRES_DB=rubrel \
    -p "127.0.0.1:${pg_port}:5432" "${RUBREL_SITE_PG_IMAGE:-pgvector/pgvector:pg18@sha256:63e9cea029fb69c2afb405eadc3e39e40d0619028d7745d203c04fd3352d3f2d}" >/dev/null
  RUBREL_SITE_DATABASE_URL="postgres://postgres@127.0.0.1:${pg_port}/rubrel?sslmode=disable"
  for _ in $(seq 1 60); do
    docker exec "$container" pg_isready -U postgres -d rubrel >/dev/null 2>&1 && break
    sleep 1
  done
fi
port="${RUBREL_SITE_PORT:-$(free_port)}"
export RUBREL_DATABASE_URL="$RUBREL_SITE_DATABASE_URL"

go build -o "$workdir/rubrel" ./cmd/rubrel
# The token goes to a shell variable and to the command's environment, never to the output.
token="$("$workdir/rubrel" admin admin@example.com 2>/dev/null | tail -1)"
[[ -n "$token" ]] || { echo "::error::could not create the administrator" >&2; exit 1; }

mkdir "$workdir/media"
server_env=(RUBREL_HTTP_ADDR="127.0.0.1:${port}" RUBREL_CURSOR_KEY=site-harness-cursor-key
  RUBREL_MEDIA_DIR="$workdir/media" RUBREL_SITE_URL="http://127.0.0.1:${port}" RUBREL_MCP=on)
[[ -z "${RUBREL_SITE_THEME:-}" ]] || server_env+=(RUBREL_THEME_DIR="$RUBREL_SITE_THEME")
# shellcheck disable=SC2206 # words on purpose: NAME=value pairs
server_env+=(${RUBREL_SITE_ENV:-})
env "${server_env[@]}" "$workdir/rubrel" >"$workdir/server.log" 2>&1 &
server_pid=$!
for _ in $(seq 1 60); do
  curl -fs -o /dev/null -H "Authorization: Bearer $token" "http://127.0.0.1:${port}/api/v1/collections" && break
  kill -0 "$server_pid" 2>/dev/null || { cat "$workdir/server.log" >&2; exit 1; }
  sleep 1
done

status=0
RUBREL_SITE_URL="http://127.0.0.1:${port}" RUBREL_SITE_TOKEN="$token" RUBREL_SITE_CONTAINER="$container" "$@" 2>&1 | sed "s/$token/[token]/g" || status=${PIPESTATUS[0]}
if [[ $status -ne 0 ]]; then
  echo "--- server log (errors) ---" >&2
  grep -E "ERROR|panic" "$workdir/server.log" | tail -20 >&2 || true
fi
exit "$status"

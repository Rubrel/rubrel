#!/usr/bin/env bash
# Harness gate "Upgrade between versions" (docs/specs/Harness.md; ADR 0101): the previous version creates a site and
# serves it, this version opens the same database and serves the same content, then the down scripts of what this
# version added bring the database back and the previous version serves it again. core/database tests every migration on
# its own; this is the whole server of both versions, on one database.
#
# Usage: tools/upgrade-drill.sh FOLDER     a new folder for its files (make upgrade-drill)
#   UPGRADE_FROM   the previous version: a tag or a commit (default: the last tag before this commit, or without one
#                  CONTRACT_BASE_REF, the branch a pull request targets, or else the commit before this one)
set -euo pipefail

cd "$(dirname "$0")/.."
workdir="${1:?usage: tools/upgrade-drill.sh FOLDER}"
fail() { echo "::error::upgrade drill: $*"; exit 1; }
from="${UPGRADE_FROM:-$(git describe --tags --abbrev=0 --match 'v*' 'HEAD^' 2>/dev/null || true)}"
if [[ -z "$from" ]]; then
  from="${CONTRACT_BASE_REF:-origin/main}"
  # On the base branch itself, that is this very commit: take the one before.
  [[ "$(git rev-parse "$from^{commit}" 2>/dev/null)" != "$(git rev-parse HEAD)" ]] || from='HEAD^'
fi
git cat-file -e "$from^{commit}" 2>/dev/null || fail "$from is not a commit of this clone"
echo "upgrade drill: from $(git log -1 --format='%h %s' "$from") to this tree"

mkdir "$workdir/previous"
git archive "$from" | tar -x -C "$workdir/previous"
(cd "$workdir/previous" && go build -o ../rubrel-previous ./cmd/rubrel)
go build -o "$workdir/rubrel" ./cmd/rubrel

container="rubrel-upgrade-pg-$$" server_pid=""
stop() {
  [[ -n "$server_pid" ]] || return 0
  kill "$server_pid" 2>/dev/null || true
  wait "$server_pid" 2>/dev/null || true
  server_pid=""
}
# --rm: the container goes when it stops, with the throwaway database in it.
trap 'stop; docker stop "$container" >/dev/null 2>&1 || true' EXIT
docker run -d --rm --name "$container" -e POSTGRES_HOST_AUTH_METHOD=trust -e POSTGRES_DB=rubrel -p 127.0.0.1::5432 \
  "${RUBREL_SITE_PG_IMAGE:-pgvector/pgvector:pg18@sha256:63e9cea029fb69c2afb405eadc3e39e40d0619028d7745d203c04fd3352d3f2d}" >/dev/null
# Over TCP: while it initializes, the image answers on its socket only, then restarts.
for _ in $(seq 1 60); do
  docker exec "$container" pg_isready -h 127.0.0.1 -U postgres -d rubrel >/dev/null 2>&1 && break
  sleep 1
done
sql() { docker exec -i "$container" psql -X -q -v ON_ERROR_STOP=1 -U postgres -d rubrel -At "$@"; }
port="$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')"
base="http://127.0.0.1:$port"
address="$(docker port "$container" 5432/tcp | head -1)"
export RUBREL_DATABASE_URL="postgres://postgres@$address/rubrel?sslmode=disable"

start() { # start BINARY THEME
  env RUBREL_HTTP_ADDR="127.0.0.1:$port" RUBREL_CURSOR_KEY=upgrade-drill-cursor-key-of-32-chars RUBREL_SITE_URL="$base" \
    RUBREL_THEME_DIR="$2" RUBREL_RENDER_ENGINE=templ "$1" >"$workdir/server.log" 2>&1 &
  server_pid=$!
  for _ in $(seq 1 60); do
    curl -fs -o /dev/null "$base/ready" && return 0
    kill -0 "$server_pid" 2>/dev/null || { cat "$workdir/server.log"; fail "$1 does not start on this database"; }
    sleep 0.5
  done
  fail "$1 is not ready after 30 s"
}
# Left out: what a server writes by running, and the permissions a new version may grant.
tables="SELECT string_agg(format('SELECT %L AS t, count(*) AS n FROM %I', tablename, tablename), ' UNION ALL ' ORDER BY tablename)
  FROM pg_tables WHERE schemaname = 'public' AND tablename NOT IN ('audit_log', 'agent_traffic', 'rubrel_migrations', 'permissions')"
counts() { sql -c "$(cat "$workdir/tables.sql")" | LC_ALL=C sort; }
migrations() { sql -c 'SELECT name FROM rubrel_migrations ORDER BY name'; }
# What people wrote, by what the server answers. A later version may add members to an answer: only these must stay.
content() {
  curl -fsS -H "Authorization: Bearer $token" "$base/api/v1/collections/articles/entries" >"$workdir/entries.json"
  python3 -c '
import json, sys
for e in sorted(json.load(open(sys.argv[1]))["entries"], key=lambda e: e["slug"]):
    print(json.dumps({k: e[k] for k in ("id", "collection", "slug", "locale", "status", "data")}, sort_keys=True))' "$workdir/entries.json"
  curl -fsS -H 'Accept: text/markdown' "$base/articles/hello"
}

token="$("$workdir/rubrel-previous" admin admin@example.com 2>/dev/null | tail -1)"
[[ -n "$token" ]] || fail "the previous version cannot create its administrator"
start "$workdir/rubrel-previous" "$workdir/previous/themes/demo"
RUBREL_SITE_URL="$base" RUBREL_SITE_TOKEN="$token" tools/seed-public-site.sh true
sql -c "$tables" >"$workdir/tables.sql"
content >"$workdir/content.before"
counts >"$workdir/counts.before"
migrations >"$workdir/migrations.before"
grep -q "A second level" "$workdir/content.before" || fail "the seed is not served by the previous version"
stop

start "$workdir/rubrel" themes/demo
content >"$workdir/content.after"
diff "$workdir/content.before" "$workdir/content.after" || fail "the content changed with the upgrade"
counts >"$workdir/counts.after"
diff "$workdir/counts.before" "$workdir/counts.after" || fail "rows were lost or added by the upgrade"
migrations >"$workdir/migrations.after"
curl -fsS -X POST "$base/api/v1/collections/articles/entries" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -o /dev/null -d '{"slug":"after","data":{"title":"Written after the upgrade"}}' || fail "writes do not work after the upgrade"
stop

# Back, as docs/DEPLOYMENT.md says to: the down script of each migration this version added, newest first.
added="$(LC_ALL=C comm -13 <(LC_ALL=C sort "$workdir/migrations.before") <(LC_ALL=C sort "$workdir/migrations.after") | LC_ALL=C sort -r)"
for name in $added; do
  { echo 'BEGIN;'; cat "core/database/migrations/$name.down.sql"; echo "DELETE FROM rubrel_migrations WHERE name = '$name'; COMMIT;"; } |
    sql || fail "$name does not go down on a database in service"
done
migrations | diff "$workdir/migrations.before" - || fail "the history is not the one of before"
start "$workdir/rubrel-previous" "$workdir/previous/themes/demo"
content | grep -v '"slug": "after"' | diff "$workdir/content.before" - || fail "the content changed on the way back"
stop
echo "upgrade drill: up and back, same content; migrations: ${added:-none new}"

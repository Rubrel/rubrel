#!/usr/bin/env bash
# Harness gate "Restore drill" (docs/specs/Harness.md, "Automated drills"; ADR 0101): backs up a running site,
# restores it into a new database and a new media folder, checks every row and file, then starts a server there and
# compares what a visitor and the API get. Also checks that what must be refused is.
#
# Usage: make restore-drill, which runs it through tools/with-site.sh and tools/seed-public-site.sh with
#   tools/restore-drill.sh FOLDER     a new folder for its files; FOLDER/media is the media folder of the site
# The folder is left there to look at (under bin/, which git ignores).
set -euo pipefail

cd "$(dirname "$0")/.."
base="${RUBREL_SITE_URL:?run through tools/with-site.sh}"
token="${RUBREL_SITE_TOKEN:?run through tools/with-site.sh}"
container="${RUBREL_SITE_CONTAINER:?the database must be a container started by tools/with-site.sh}"
workdir="${1:?usage: tools/restore-drill.sh FOLDER}"
server_pid=""
trap '[[ -z "$server_pid" ]] || kill "$server_pid" 2>/dev/null || true' EXIT
fail() { echo "::error::restore drill: $*"; exit 1; }
refused() { # refused WHY COMMAND...
  local why="$1"
  shift
  if "$@" >"$workdir/refused.log" 2>&1; then fail "$why was accepted"; fi
  echo "refused, as it must be: $why ($(tail -1 "$workdir/refused.log"))"
}
in_db() { echo "docker exec -i -e PGUSER=postgres -e PGDATABASE=$1 $container"; }
sql() { docker exec "$container" psql -X -U postgres -d "$1" -At -c "$2"; }
call() { curl -fsS -H "Authorization: Bearer $token" "$@"; }

# A file in the library, through the front door: the seed has none.
picture="$workdir/dot.png"
python3 -c 'import base64, sys; sys.stdout.buffer.write(base64.b64decode(sys.argv[1]))' \
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==" >"$picture"
upload="$(call -X POST "$base/api/v1/uploads/" -o /dev/null -D - -H 'Tus-Resumable: 1.0.0' \
  -H "Upload-Length: $(wc -c <"$picture" | tr -d ' ')" -H "Upload-Metadata: filename $(printf dot.png | base64)" |
  tr -d '\r' | awk 'tolower($1) == "location:" { print $2 }')"
[[ -n "$upload" ]] || fail "the upload was not created"
call -X PATCH "$base/api/v1/uploads/${upload##*/uploads/}" -o /dev/null -H 'Tus-Resumable: 1.0.0' -H 'Upload-Offset: 0' \
  -H 'Content-Type: application/offset+octet-stream' --data-binary "@$picture"
[[ "$(sql rubrel 'SELECT count(*) FROM assets')" == 1 ]] || fail "the file is not in the library"

RUBREL_PG="$(in_db rubrel)" RUBREL_MEDIA_DIR="$workdir/media" deploy/backup.sh "$workdir/backup"

restore() { RUBREL_PG="$(in_db "$1")" RUBREL_MEDIA_DIR="$2" deploy/restore.sh "$3"; }
refused "a restore over a site" restore rubrel "$workdir/elsewhere" "$workdir/backup"
sql rubrel 'CREATE DATABASE drill' >/dev/null
refused "a restore over media files" restore drill "$workdir/media" "$workdir/backup"
cp -R "$workdir/backup" "$workdir/damaged"
printf 'x' >>"$workdir/damaged/database.dump"
refused "a damaged backup" restore drill "$workdir/elsewhere" "$workdir/damaged"
[[ "$(sql drill "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'")" == 0 ]] || fail "a refused restore wrote something"

started="$SECONDS"
restore drill "$workdir/restored" "$workdir/backup"
echo "restored in $((SECONDS - started)) s"

# A backup whose library lacks a file says which one. Its sums are right: only the comparison with the library tells.
sql rubrel 'CREATE DATABASE incomplete' >/dev/null
cp -R "$workdir/backup" "$workdir/incomplete"
mkdir "$workdir/nothing"
tar -cf "$workdir/incomplete/media.tar" -C "$workdir/nothing" .
(cd "$workdir/incomplete" && python3 -c '
import hashlib, pathlib
print("".join(f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.name}\n" for p in sorted(pathlib.Path(".").iterdir()) if p.name != "SHA256SUMS"), end="")' >"$workdir/sums" && mv "$workdir/sums" SHA256SUMS)
refused "a backup that lacks a file" restore incomplete "$workdir/restored-incomplete" "$workdir/incomplete"
grep -q 'originals/.* is missing' "$workdir/refused.log" || fail "the missing file is not named"

# The two databases, table by table, by their own count and not the backup's. Nothing wrote to the site since.
tables="SELECT string_agg(format('SELECT %L AS t, count(*) AS n FROM %I', tablename, tablename), ' UNION ALL ' ORDER BY tablename)
  FROM pg_tables WHERE schemaname = 'public' AND tablename NOT IN ('audit_log', 'sessions', 'webauthn_ceremonies')"
query="$(sql rubrel "$tables")"
diff <(sql rubrel "$query" | LC_ALL=C sort) <(sql drill "$query" | LC_ALL=C sort) || fail "the tables differ"
(( $(sql drill "SELECT count(*) FROM audit_log WHERE action <> 'backup.restore'") >= 5 )) || fail "the audit log is not there"

# The restored site, as a visitor and the API see it. Only the nonce of a page may differ.
port="$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')"
pg_port="$(docker port "$container" 5432/tcp | head -1 | sed 's/.*://')"
go build -o "$workdir/rubrel" ./cmd/rubrel
env RUBREL_DATABASE_URL="postgres://postgres@127.0.0.1:${pg_port}/drill?sslmode=disable" RUBREL_HTTP_ADDR="127.0.0.1:$port" \
  RUBREL_CURSOR_KEY=restore-drill-cursor-key-of-32-chars RUBREL_SITE_URL="$base" RUBREL_THEME_DIR=themes/demo \
  RUBREL_RENDER_ENGINE=templ RUBREL_MEDIA_DIR="$workdir/restored" "$workdir/rubrel" >"$workdir/server.log" 2>&1 &
server_pid=$!
for _ in $(seq 1 60); do
  curl -fs -o /dev/null "http://127.0.0.1:$port/ready" && break
  kill -0 "$server_pid" 2>/dev/null || { cat "$workdir/server.log"; fail "the server does not start on the restored database"; }
  sleep 0.5
done
page() { curl -fsS -H 'Accept: text/html' "$1" | sed -E 's/nonce="[^"]*"/nonce=""/g'; }
for path in /articles/hello /articles/second /; do
  page "$base$path" >"$workdir/before.html"
  page "http://127.0.0.1:$port$path" >"$workdir/after.html"
  [[ -s "$workdir/before.html" ]] || fail "$path is empty"
  diff "$workdir/before.html" "$workdir/after.html" || fail "$path is not the page it was"
done
page "http://127.0.0.1:$port/articles/hello" >"$workdir/after.html"
grep -q "A front page for everyone" "$workdir/after.html" || fail "the page lost its content"
call "http://127.0.0.1:$port/api/v1/collections/articles/entries" >"$workdir/entries.json"
python3 -c '
import json, sys
found = sorted(e["slug"] for e in json.load(open(sys.argv[1]))["entries"])
sys.exit(0 if found == ["hello", "second", "third"] else f"entries: {found}")' "$workdir/entries.json" || fail "the API does not list the entries"
call "http://127.0.0.1:$port/api/v1/search?q=paragraph" >"$workdir/search.json"
python3 -c 'import json, sys; sys.exit(0 if json.load(open(sys.argv[1]))["hits"] else "no hit")' "$workdir/search.json" || fail "the search finds nothing"
echo "restore drill: the restored site serves the same pages, entries, files and search"

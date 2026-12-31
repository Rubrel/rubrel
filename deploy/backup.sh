#!/usr/bin/env bash
# Backs a site up into a new folder: the database, the media files of a local library, and what is needed to
# check both (docs/DEPLOYMENT.md, "Backup and restore"; ADR 0101). The site keeps running.
#
# Usage: deploy/backup.sh FOLDER        FOLDER must not exist
#
# The database is found with PostgreSQL's own variables (PGHOST, PGPORT, PGUSER, PGDATABASE, and PGPASSFILE or
# PGPASSWORD): never a URL on the command line, which every user of the machine could read. Environment:
#   RUBREL_PG         what to put before psql and pg_dump, to run those of a container of the server's version:
#                     "docker compose -f deploy/docker-compose.yml exec -T -e PGUSER=rubrel -e PGDATABASE=rubrel db"
#   RUBREL_MEDIA_DIR  the local media folder. Unset, no file is copied: with a bucket, turn its versioning on
set -euo pipefail
export COPYFILE_DISABLE=1 # or macOS adds files of its own to the archive
umask 077 # a backup holds everything the site does

target="${1:?usage: deploy/backup.sh FOLDER}"
fail() { echo "backup: $*" >&2; exit 1; }
[[ $# -eq 1 ]] || fail "one folder is expected"
[[ ! -e "$target" ]] || fail "$target already exists"
if command -v sha256sum >/dev/null; then sha() { sha256sum "$@"; }; else sha() { shasum -a 256 "$@"; }; fi
read -r -a pg <<<"${RUBREL_PG:-}"
run() { ${pg[@]+"${pg[@]}"} "$@"; }
sql() { run psql -X -v ON_ERROR_STOP=1 -At -c "$1"; }

# An older pg_dump refuses a newer server, and says so late: ask first.
server="$(sql 'SHOW server_version_num')" || fail "the database does not answer"
client="$(run pg_dump --version | sed -E 's/^[^0-9]*([0-9]+).*/\1/')"
(( client >= server / 10000 )) || fail "pg_dump $client cannot read PostgreSQL $((server / 10000)): see RUBREL_PG"
schema="$(sql 'SELECT max(name) FROM rubrel_migrations')" || fail "this is not the database of a Rubrel site"

# The folder takes its name once it is whole: whatever stops the script leaves none that looks like a backup.
partial="$target.partial"
mkdir -p "$(dirname "$target")"
mkdir "$partial" || fail "another backup is under way, or one was interrupted: remove $partial"

run pg_dump --format=custom --no-owner --no-privileges >"$partial/database.dump"
# The rows of each table as the dump holds them, not as the running site does by now. It also reads the dump whole.
run pg_restore --data-only --file=- <"$partial/database.dump" | awk '
  !copying && /^COPY .* FROM stdin;$/ { table = $2; rows = 0; copying = 1; next }
  copying && $0 == "\\." { printf "%s\t%d\n", table, rows; copying = 0; next }
  copying { rows++ }' | LC_ALL=C sort >"$partial/rows.tsv"
grep -q '^public\.users	' "$partial/rows.tsv" || fail "the dump is not readable"

# After the database: a file added meanwhile is too many, never missing. Uploads in progress are left out.
media=none
if [[ -n "${RUBREL_MEDIA_DIR:-}" ]]; then
  media=files
  tar -cf "$partial/media.tar" -C "$RUBREL_MEDIA_DIR" --exclude=./staging --exclude='*.part' .
fi
printf 'format\t1\ncreated\t%s\npostgresql\t%s\nmigration\t%s\nmedia\t%s\n' \
  "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$((server / 10000))" "$schema" "$media" >"$partial/manifest.tsv"
(cd "$partial" && sha -- * >SHA256SUMS)
mv "$partial" "$target"
echo "backup: $target ($(awk '{ n += $2 } END { print n }' "$target/rows.tsv") rows, media: $media)"

#!/usr/bin/env bash
# Restores a folder made by deploy/backup.sh into an EMPTY database and an empty media folder, and checks that
# everything arrived (docs/DEPLOYMENT.md, "Backup and restore"; ADR 0101). It never overwrites: to replace a
# site, restore beside it, look, then point the server at the new database.
#
# Usage: deploy/restore.sh FOLDER       same environment as deploy/backup.sh, for the database to fill
#
# Then start the server: it applies the migrations made since the backup. Everyone signs in again. A token revoked
# or a person erased since the backup is back: revoke and erase again (docs/PRIVACY.md).
set -euo pipefail
umask 077

source="${1:?usage: deploy/restore.sh FOLDER}"
fail() { echo "restore: $*" >&2; exit 1; }
[[ $# -eq 1 ]] || fail "one folder is expected"
[[ -f "$source/manifest.tsv" ]] || fail "$source is not a backup"
if command -v sha256sum >/dev/null; then sha() { sha256sum "$@"; }; else sha() { shasum -a 256 "$@"; }; fi
read -r -a pg <<<"${RUBREL_PG:-}"
run() { ${pg[@]+"${pg[@]}"} "$@"; }
sql() { run psql -X -v ON_ERROR_STOP=1 -At -F $'\t' -c "$1"; }
manifest() { awk -F '\t' -v key="$1" '$1 == key { print $2 }' "$source/manifest.tsv"; }

(cd "$source" && sha -c SHA256SUMS >/dev/null) || fail "the backup is damaged: a file does not match SHA256SUMS"
[[ "$(manifest format)" == 1 ]] || fail "this backup was made by a later version of the script"
server="$(sql 'SHOW server_version_num')" || fail "the database does not answer"
(( server / 10000 >= $(manifest postgresql) )) || fail "the backup comes from PostgreSQL $(manifest postgresql), this is $((server / 10000))"
[[ "$(sql "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'")" == 0 ]] || fail "the database is not empty"
media="$(manifest media)"
if [[ "$media" == files ]]; then
  dir="${RUBREL_MEDIA_DIR:?the backup holds media files: set RUBREL_MEDIA_DIR to an empty folder}"
  mkdir -p "$dir"
  [[ -z "$(ls -A "$dir")" ]] || fail "$dir is not empty"
fi

# One transaction: a restore that fails leaves the database empty.
run pg_restore --dbname="$(sql "SELECT current_database()")" --no-owner --no-privileges --exit-on-error --single-transaction \
  <"$source/database.dump"
wrong=0
while IFS=$'\t' read -r table rows; do
  found="$(sql "SELECT count(*) FROM $table" </dev/null)"
  [[ "$found" == "$rows" ]] || { echo "restore: $table has $found rows, the backup $rows" >&2; wrong=1; }
done <"$source/rows.tsv"
(( wrong == 0 )) || fail "rows are missing"

# A session opened before the backup must not open again, whoever kept its cookie.
run psql -X -q -v ON_ERROR_STOP=1 >/dev/null <<'SQL'
BEGIN;
DELETE FROM sessions;
DELETE FROM webauthn_ceremonies;
INSERT INTO audit_log (actor_kind, actor_id, action, target) VALUES ('user', 'system', 'backup.restore', 'database');
COMMIT;
SQL

if [[ "$media" == files ]]; then
  tar -xf "$source/media.tar" -C "$dir"
  # Every original the library lists is there, and is what was uploaded. All that is wrong is told, not the first.
  sql 'SELECT sha256, storage_key FROM assets ORDER BY storage_key' | {
    wrong=0
    while IFS=$'\t' read -r sum key; do
      if [[ ! -f "$dir/$key" ]]; then
        echo "restore: $key is missing" >&2
      elif [[ "$(sha "$dir/$key" | cut -d ' ' -f 1)" != "$sum" ]]; then
        echo "restore: $key is damaged" >&2
      else
        continue
      fi
      wrong=1
    done
    (( wrong == 0 ))
  } || fail "the database is restored, the files above are not: one deleted during the backup is not in it"
fi
echo "restore: done ($(awk '{ n += $2 } END { print n }' "$source/rows.tsv") rows of $(manifest created), media: $media)"

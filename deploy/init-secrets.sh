#!/bin/sh
# Writes the secrets docker-compose.yml reads, once, into deploy/secrets/ (never committed). The folder is
# yours alone (0700), which is what keeps other people of the host out; the files are readable (0644) because
# compose mounts them as they are and the containers do not run as you. Run it again and it leaves what exists alone.
set -eu
dir="$(dirname "$0")/secrets"
mkdir -p "$dir"
chmod 700 "$dir"
random() { head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n'; }
write() { # name value
  if [ ! -e "$dir/$1" ]; then
    (umask 022 && printf '%s' "$2" >"$dir/$1")
    echo "wrote $dir/$1"
  fi
}
if [ ! -e "$dir/db_password" ]; then write db_password "$(random)"; fi
write database_url "postgres://rubrel:$(cat "$dir/db_password")@db:5432/rubrel?sslmode=disable"
write cursor_key "$(random)"
write preview_key "$(random)"

#!/usr/bin/env bash
# Harness gate "generated code up to date": runs every generator, then fails if any file changed.
# Compares checksums of tracked and untracked (non-ignored) files before and after, so it works on a
# dirty working tree too (make check before committing), and catches new untracked generated files.
set -euo pipefail

snapshot() {
  git ls-files -z --cached --others --exclude-standard | sort -z | xargs -0 shasum -a 256 2>/dev/null || true
}

before="$(mktemp)"; after="$(mktemp)"
trap 'rm -f "$before" "$after"' EXIT

snapshot >"$before"
go generate ./...
python3 tools/gen_theme.py >/dev/null
snapshot >"$after"

if ! diff -u "$before" "$after"; then
  echo "::error::Generated code is out of date: run \"make generate\" and commit the result (never edit a generated file by hand)." >&2
  exit 1
fi
echo "Generated code is up to date."

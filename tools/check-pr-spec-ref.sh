#!/usr/bin/env bash
# Fails unless the PR body fills the "Spec :" line of .github/pull_request_template.md with at least one
# requirement (F-CONT-01) or ADR (ADR-0014) reference. HTML comments are stripped first, so the example
# references in the template's comment never count. Body is read from $PR_BODY (never interpolated by CI).
set -euo pipefail

body="${PR_BODY-}"
uncommented="$(printf '%s' "$body" | tr -d '\r' | perl -0pe 's/<!--.*?-->//gs')"
spec_line="$(printf '%s\n' "$uncommented" | grep -m1 -E '^[[:space:]]*Spec[[:space:]]*:' || true)"

if [[ -z "$spec_line" ]]; then
  echo "::error::La ligne « Spec : » du gabarit de PR est absente. Reprenez .github/pull_request_template.md." >&2
  exit 1
fi

refs="$(printf '%s' "${spec_line#*:}" | grep -oE '\b(F-[A-Z]+-[0-9]{2}|ADR[- ]?[0-9]{4})\b' || true)"
if [[ -z "$refs" ]]; then
  echo "::error::Référence de spec manquante : renseignez « Spec : » avec un identifiant F-XXX-NN ou ADR-NNNN." >&2
  exit 1
fi

echo "Référence(s) de spec : $(printf '%s' "$refs" | paste -sd, -)"

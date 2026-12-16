#!/usr/bin/env bash
# Gives the demo theme something to render: an articles collection with three published entries, one of
# them using the theme's hero block. Runs on the site that tools/with-site.sh provides.
#
# Usage: RUBREL_SITE_THEME=themes/demo tools/with-site.sh tools/seed-public-site.sh COMMAND...
# Runs COMMAND afterwards (with the same environment, plus RUBREL_SITE_PAGES: the public paths, space separated).
set -euo pipefail

base="${RUBREL_SITE_URL:?run through tools/with-site.sh}"
token="${RUBREL_SITE_TOKEN:?run through tools/with-site.sh}"
call() { curl -fsS -H "Authorization: Bearer $token" -H 'Content-Type: application/json' "$@"; }

call -X POST "$base/api/v1/collections" -o /dev/null -d '{"handle":"articles","name":"Articles","url_pattern":"/articles/{slug}",
  "schema":{"type":"object","required":["title"],"properties":{"title":{"type":"string"},
  "body":{"type":"object","properties":{"type":{"const":"doc"}}}}}}'

# The site's own title and description, as an owner sets them (ADR 0051): pages carry them as meta tags.
call -X PUT "$base/api/v1/seo/settings" -o /dev/null -d '{"title":"Demo site","description":"The reference site of the demo theme."}'

publish() { # publish SLUG BODY_JSON
  local id
  id="$(call -X POST "$base/api/v1/collections/articles/entries" -d "{\"slug\":\"$1\",\"data\":{\"title\":\"$2\",\"seo\":{\"description\":\"$2, an article of the demo site.\"},\"body\":$3}}" |
    python3 -c 'import json, sys; print(json.load(sys.stdin)["id"])')"
  call -X POST "$base/api/v1/collections/articles/entries/$id/publish" -o /dev/null -d '{"revision":1}'
}

text() { printf '{"type":"paragraph","content":[{"type":"text","text":"%s"}]}' "$1"; }
heading() { printf '{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"%s"}]}' "$1"; }
publish hello "Hello" "{\"type\":\"doc\",\"content\":[{\"type\":\"hero\",\"attrs\":{\"headline\":\"A front page for everyone\"}},$(text "The first paragraph."),$(heading "A second level"),$(text "Text under a heading, long enough to wrap onto more than one line on a narrow screen, so that the layout is tested.")]}"
publish second "A second article" "{\"type\":\"doc\",\"content\":[$(text "Short.")]}"
publish third "A third article" "{\"type\":\"doc\",\"content\":[$(heading "Heading"),$(text "Body.")]}"

export RUBREL_SITE_PAGES="/ /articles/hello /articles/second /articles/third"
exec "$@"

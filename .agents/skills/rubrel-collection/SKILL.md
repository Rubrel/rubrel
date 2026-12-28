---
name: rubrel-collection
description: Create or change a Rubrel collection (a kind of content such as articles or pages) and its fields, through the content model, the admin or the REST API. Use when a task adds a content type, adds, renames or removes a field, sets the URL pattern or sort order of a collection, or creates entries by script.
---

# Create a collection

A collection is one kind of content. Its fields are described once, as a content model that compiles to a
JSON Schema (ADR 0050, `core/model`). The admin form, the API validation, the MCP tools and the contextual
help all derive from that schema: never write a validation rule or a field list anywhere else.

## Before you start

- Read `core/model/model.go`: the field types (`text`, `textarea`, `richtext`, `number`, `boolean`, `date`,
  `datetime`, `select`, `reference`, `media`, `link`, `color`, `geolocation`, `group`, `repeater`, `blocks`,
  `json`, `set`) and their settings (`required`, `indexed`, `when`, `min_length`, `options`, `to`, `accept`...).
- You need a running server and a token: see the `rubrel-harness` skill ("Run the server"). The token comes
  from `rubrel admin <email>`; keep it in a shell variable and never print it or write it to a file.

## Steps

1. Choose the `handle` (lowercase slug, used in URLs and in permissions: `entries:<handle>.<action>`), the
   `name`, the `url_pattern` (`/articles/{slug}`; leave it out for content that has no page) and the `sort`
   (`date`, `manual` or `tree`, ADR 0078). `related: true` shows related entries: those an editor pins, then
   those that share terms of a classification the entries point to (ADR 0093).
2. Describe the fields as a model: one blueprint (`key: "default"`) with its `fields`. The admin's own default is
   a required `title` (`text`, `max_length` 200) and a `body` of type `blocks` (`admin/src/admin/model.ts`,
   `defaultModel`). Mark a field `indexed` only if you sort or filter on it.
3. Create it, in the admin ("New collection") or with the API:

   ```sh
   curl -sS -X POST "$RUBREL_URL/api/v1/collections" \
     -H "Authorization: Bearer $RUBREL_TOKEN" -H "Content-Type: application/json" \
     -d '{"handle":"articles","name":"Articles","url_pattern":"/articles/{slug}",
          "model":{"blueprints":[{"key":"default","fields":[
            {"key":"title","type":"text","label":"Title","required":true,"max_length":200},
            {"key":"body","type":"blocks","label":"Content"}]}]}}'
   ```

   Give `model` or `schema` (a JSON Schema 2020-12), not both. A menu or global content uses `kind`
   (ADR 0055) and has screens of its own.
4. Creating a collection gives the default roles their grants on it (ADR 0053). One that existed before has no
   grants: grant them in the roles screen.
5. Change the fields later with `PUT /api/v1/collections/{collection}/model` (`based_on` is the schema version you
   edited; a stale one is a 409). Use `"dry_run": true` first: a change that would lose stored data is refused
   with the entries it affects, until `migrations` says what becomes of them (F-CONT-09).
6. Add content: `POST /api/v1/collections/{collection}/entries` with `{"slug": "...", "data": {...}}` makes a
   draft. Publishing is a separate, permissioned step (`POST .../publish` with the `revision` you read).
7. If the collection has a `url_pattern`, its pages come from the theme's templates: see `rubrel-theme`.

## Keep the schema in Git

`GET /api/v1/schema/files` returns every collection and field set as files whose bytes depend on the model alone
(ADR 0094). Write them to a folder and commit it:

```sh
rm -rf schema && curl -sS -H "Authorization: Bearer $RUBREL_TOKEN" "$RUBREL_URL/api/v1/schema/files" |
  jq -r '.files[] | [.path, (.content | @base64)] | @tsv' |
  while read -r file content; do
    mkdir -p "schema/$(dirname "$file")" && printf %s "$content" | base64 -d >"schema/$file"
  done
```

Import them on another site, first with `dry_run`. A change that would lose stored data is refused until
`migrations`, by collection, says what becomes of it; nothing is ever deleted.

```sh
(cd schema && for f in */*.json; do jq -Rs --arg path "$f" '{path: $path, content: .}' "$f"; done) |
  jq -s '{dry_run: true, files: .}' |
  curl -sS -X POST "$RUBREL_URL/api/v1/schema/files" -H "Authorization: Bearer $RUBREL_TOKEN" \
    -H "Content-Type: application/json" -d @-
```

## Check

- `GET /api/v1/collections/<handle>` returns the model and the compiled schema.
- Add a test with the change, citing the requirement (`F-CONT-01`...): `core/model/model_test.go` for the model,
  `core/api/*_test.go` for the routes (they need `RUBREL_TEST_DATABASE_URL`).
- A new API field or route changes `api/openapi.json`: regenerate it (`rubrel-harness`).

## Do not

- Do not give a collection a handle that collides with another once camelCased: its capabilities are named
  `<handle in camelCase>.<action>` (`core/entrycapability`).
- Do not widen a permission to make a test pass. A permission change is a sensitive zone: ask for review.

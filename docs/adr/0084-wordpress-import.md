# 0084. WordPress import from a WXR file or the REST API, as drafts, with a report

- Status: Proposed
- Date: 2026-12-15
- Deciders: Olivier
- Target version: v1.0
- Source: `docs/specs/Vision-and-functional.md` (F-IMP-01, F-IMP-02), `docs/ROADMAP-STATUS.md` (lane T)
- Refines: [0013](0013-permission-and-token-model.md), [0052](0052-accounts-audit-and-reauthentication.md), [0054](0054-uploads-are-decoded-before-they-are-accepted.md), [0077](0077-signed-webhooks-and-the-outgoing-request-guard.md)

## Context

Most sites Rubrel will replace run WordPress. Moving one by hand with scripts (the skill
`rubrel-wordpress-migration`) works but every project reinvents the same reader, the same block converter and
the same report. The import is also the feature that touches the most risky surfaces at once: it reads a large
file somebody uploaded, it makes the server fetch addresses written in that file, it writes many entries and
files, and it can hold the permissions of whoever starts it.

## Decision

### One package, two readers: `core/wpimport`

- **Sources** implement `Source.Walk(ctx, Visitor)`: the WXR reader (`NewWXR`) streams an export file, the
  REST reader (`NewREST`) pages through `/wp-json/wp/v2` (with the `?rest_route=` fallback for plain
  permalinks). Both yield authors, terms, items and attachments to the same visitor, so everything after the
  reader is shared. The source's identity is its host, so an export and the REST API of one site share the
  same map.
- **Defensive parsing.** The WXR reader uses `encoding/xml` in strict mode on a token stream: a DOCTYPE (so no
  entity, internal or external) is refused, depth is capped, the text of one element has a budget, the file
  has a size limit read through a `LimitReader`, and the count of items is capped. Nothing is loaded whole.
  `FuzzWXR` and `FuzzBlocks` are the fuzz targets.
- **Media goes through `core/outbound` only**, with a policy made by `outbound.Import` (3 redirects, 30 s, a
  limit on the answer) and the operator's own allow-lists. A file that is truncated, empty, over the limit or
  answered with an error is a line of the report. Every file is given to `media.Service.Ingest`, so type
  sniffing, decoding, SVG refusal, size limits and duplicate detection apply as they do for an upload. An
  identical file already in the library is kept as a second asset and noted, never silently merged.
- **Blocks.** Gutenberg's comment delimiters and the HTML between them are read with `golang.org/x/net/html`.
  Core blocks (paragraph, heading, list, quote, code, separator, image, gallery, table, columns, group,
  buttons, file, details, embeds as links) become Rubrel blocks; classic-editor HTML is converted the same
  way. Anything else, including a plugin's block and every shortcode, becomes a **placeholder**: a block
  quote reading "To rework: ..." followed by the source as a code block. Raw HTML is kept as text, never as
  markup. No Gutenberg code, CSS or text is used (ADR 0010); only the shape of the exported content is read.
- **ACF fields.** A custom field with its `_name` partner pointing to a `field_` key is an ACF field. It is
  stored when the collection has a field of that key and its value fits it. A value PHP serialized
  (repeaters, galleries, relationships) is **not** unserialized: it is listed for hand rework.

### Safe by construction

- **Drafts only.** Entries are made with `content.Service.CreateEntry`, which always creates a draft. The
  package never refers to a publish, schedule or restore call, and a test reads its source to keep it so.
  Trashed and auto-draft items are skipped; a password-protected page is imported unprotected and listed.
- **Idempotent.** `import_items(site, kind, source_id) -> target` maps every source item, term and file to what
  it became, with a fingerprint of what was read. A second run finds them again and changes nothing; a source
  that changed since is reported as "changed at the source" and **not** applied, so an editor's work is never
  overwritten. An entry that was deleted since is made again.
- **Dry run.** The same code runs without writing anything: no collection, entry, file, redirect or mapping.
  Its report says what a real run would do (F-IMP-02).
- **The importing user's rights apply.** A run executes as the principal that started it, so every write goes
  through the services' own permission checks: without `entries.create` an entry is a skipped line ("not
  allowed"). The importer itself checks `schema.manage` before it makes a collection and `settings.manage`
  before it adds a redirect, because those services have no permit of their own.
- **Permission `imports.manage`**, scope all, never held by a token or an agent (`ForbiddenToTokens`), granted
  by the migration to site administrators. Starting a run asks for a fresh proof of identity (ADR 0052).
  A refusal is recorded in the audit log; the start and the end of a run are written with their audit line in
  the same transaction, with counts and no content.
- **One run at a time**; a run is a goroutine of the server with its principal and its own context. The report
  is saved every two seconds, the screen polls, and a server that stops marks the run `interrupted` at the next
  start. Uploaded export files wait in `RUBREL_IMPORT_DIR` (a random name, mode 0600) and are removed after a day.
- **Authors.** WordPress authors are kept as the text field `author_name` and in the report. **No account is
  made** and no entry is attributed to another user: the importing user is the author of every draft. *Owner
  decision*: mapping them to users would need an explicit table the administrator fills in, so that a
  privileged account can never come out of a file.
- **Redirects.** For each item whose old path differs from its new one, `seo.AddRedirect(old, new)`. A path
  the site answers itself or that would chain is a skipped line.

### Administration

Routes under `/api/v1/admin/import`, served to signed-in people only, like the accounts' routes. The file
route reads a body larger than the 64 KiB of the others (`accountshttp.Extension.Limits`), up to the limit of
the service. The screen (`#/import`, lazy) has the source (a file or a site address), a few options, a dry run
button, a run button and the report: counts per kind, collections, lines to rework or skipped, content with no
equivalent, authors.

Collections that are missing are made only when the person asks and holds `schema.manage`: a post type
becomes a collection, a taxonomy a classification collection, with the fields the content showed. Existing
collections are used as they are, and the fields they lack are listed.

## Consequences

- The importing user is the author of everything, and the old authors live in a text field.
- PHP-serialized ACF values need hand rework; the report counts them.
- The REST reader reads public data only (no drafts or private content) and walks the API twice (to plan,
  then to import). An export file is the complete route.
- Uploaded files stay on the instance's disk; the server must have room for the largest export.
- Terms and files get no redirects.
- A file already in the library is not reused: the import keeps its copy and notes the duplicate.
- `core/outbound` gains `Import`, and `accountshttp.Extension` gains `Limits`.
- Migration 0020 adds `import_runs` and `import_items` and grants `imports.manage` to site administrators.

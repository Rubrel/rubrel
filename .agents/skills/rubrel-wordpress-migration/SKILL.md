---
name: rubrel-wordpress-migration
description: Migrate a WordPress site to Rubrel by hand with scripts against the two REST APIs, until the importer exists, and report what was left. Use when a task moves posts, pages, custom post types, taxonomies, media, menus or redirects from WordPress, or asks how a WordPress feature maps to Rubrel.
---

# Migrate from WordPress

## Where the importer stands

The importer (F-IMP-01 and F-IMP-02, ADR 0084, package `core/wpimport`) is built: use it first. In the admin,
**Import from WordPress** (`#/import`, permission `imports.manage`) takes a WXR export file (WordPress, Tools,
Export, all content) or the address of a site whose REST API is public, runs a **dry run** that reports what
would happen without writing anything, then a real run. It makes **drafts only**, never publishes, can be run
again without duplicates (it keeps a map from WordPress IDs to entries), brings the media through the media
service and the guarded outgoing client, converts Gutenberg and classic HTML to blocks, keeps what it cannot
convert as a "To rework:" placeholder, stores ACF fields the collection has a field for, and adds redirects from
the old paths. Read its report: it lists what was skipped and what to rework by hand.

What it does not do, and this skill still covers: authors are kept as text (no accounts are made), ACF values PHP
serialized (repeaters, galleries) are listed and not read, the REST reader sees public content only (use an
export file for drafts and private posts), menus and settings are rebuilt by hand. For those, or for a site the
importer cannot reach, migrate with a script of your own that **runs outside the server**: it reads WordPress and
writes to Rubrel's REST API. (The server's own outgoing requests go through a guard, ADR 0077.)

A script is a one-off tool of the site's repository. Keep it idempotent: it records which WordPress ID became
which Rubrel ID, so a second run changes nothing, and a failed run resumes.

## Steps

1. **Inventory** with the WordPress REST API (`/wp-json/wp/v2/types`, `/taxonomies`, `/posts`, `/pages`,
   `/media`, `/categories`, `/tags`, `/users`; page with `per_page=100&page=N`, the total is in the
   `X-WP-TotalPages` header) or a WXR export. Count each type. List the shortcodes, the blocks the content
   uses, the ACF field groups, the plugins that store content, the menus and the permalink structure.
2. **Model**: one collection per post type (skill `rubrel-collection`), the same URL shape as the old permalinks
   in `url_pattern` so that most URLs do not change. A taxonomy becomes a classification collection
   (`"classification": true`) and the posts point to it with a `reference` field. Each ACF field maps to the
   nearest field type of `core/model/model.go`; one with no equivalent is `json` or `custom`, and goes in the
   report. A menu is a collection of `kind` `menu` (ADR 0055).
3. **Media** first, so that content can point to it: upload each file through the resumable endpoint
   `/api/v1/uploads/` (tus, needs `assets.create`; ADR 0049), keep the map WordPress ID to asset ID, and copy the
   alternative text. The server refuses what it cannot decode and SVG (ADR 0054); an identical file is accepted
   and the response header `Rubrel-Duplicate-Of` says so (ADR 0078): reuse the first asset.
4. **Content**: convert WordPress HTML or blocks to Rubrel's block document, `{"type":"doc","content":[...]}`:
   `paragraph`, `heading` (`attrs.level`), `bulletList` and `orderedList` with `listItem`, text nodes with the marks
   `bold`, `italic`, `code` and `link` (`attrs.href`), and the core blocks of `core/blocks/schemas` (image,
   gallery, columns, table, button...). `admin/src/demo-theme/welcome-document.ts` shows every shape. Never copy
   WordPress's or Gutenberg's own markup or CSS (GPL, ADR 0010): convert the content, not the code. Content you
   cannot convert (an unknown shortcode, a plugin block) stays visible as a paragraph that names it, and is
   written to the report: never drop it silently.
5. **Entries**: `POST /api/v1/collections/<handle>/entries` with `slug` (the WordPress slug), `locale` and `data`.
   Entries are created as drafts. Leave them as drafts for editors to review, or publish them in a second pass with
   the publish route and the `revision` you read (a permission an agent token never holds).
6. **Redirects**: for every URL that changes, `POST /api/v1/redirects` with `{"from": "/old", "to": "/new",
   "status": 301}`. `to` must be a path of this site.
7. **Menus and settings**: rebuild menus as menu entries; title, description and `llms.txt` settings are in the
   SEO screen (`/api/v1/seo/settings`).

## Report and checks

Write a report the owner reads: items read, imported, skipped (and why) and to rework by hand (shortcodes, unknown
blocks, ACF fields with no equivalent, broken media). Then check:

- Counts match, per type, between WordPress and Rubrel (drafts included).
- A crawl of the old sitemap finds, for every URL, a 200 page or a 301.
- Ten sampled pages look right in the theme, and the public pages pass axe (`make site-check` on a copy).
- No secret in the script or its log: the WordPress application password and the Rubrel token live in environment
  variables, are sent only in `Authorization` headers, and are never printed.

## Do not

- Do not import users' passwords or private data you were not asked to move. An entry's author is the user who
  creates it; accounts are made in Rubrel, with their own sign-in (ADR 0052), when the owner decides so.
- Do not point the script at a site you are not authorised to read.

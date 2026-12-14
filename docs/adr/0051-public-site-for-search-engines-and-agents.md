# 0051. The public site for search engines and agents

- Status: Proposed
- Date: 2026-12-14
- Target version: MVP
- Source: F-SEO-01 and F-SEO-02 (`docs/specs/Vision-and-functional.md`); ADR 0012, 0013, 0022, 0038 and 0044

## Context

A published site needs titles and descriptions, canonical addresses, a sitemap, robots rules, structured data, `llms.txt`, Markdown versions of its pages and redirects. Three constraints shape them: what goes online must have been approved (ADR 0044), pages are cached and shared (ADR 0012), and a redirect must never become a way to send visitors to another site.

## Decision

### Per-entry settings live in the entry's data

`data.seo` holds `title`, `description`, `canonical` and `noindex`, checked by one JSON Schema of the core (`core/content/seo.schema.json`), from which the admin derives its panel. A collection's schema does not have to declare it, even a closed one. A collection that declares its own `seo` property keeps its meaning.

Being part of the data, it follows the publication workflow without a second mechanism: it is saved as a draft, revised, compared, restored, published with the content, and can be hidden or made read-only by a field rule. AI writes to it only as it writes drafts.

### Absolute addresses come from configuration

`RUBREL_SITE_URL` (an http or https origin) is what canonical addresses, the sitemap, `llms.txt` and structured data are written with. The request's `Host` header is never used: a forged one would be cached and served to others. Unset, there is no sitemap and no canonical address. On an https site every response carries `Strict-Transport-Security`.

A per-entry canonical address is a local path or an `https://` address.

### What Go writes, whatever the engine

Go owns the document head: title override, description, canonical, `noindex`, Open Graph and JSON-LD (`Article` in a collection sorted by date, `WebPage`, `CollectionPage` or `WebSite` otherwise), written with `json.Marshal` so that no value closes the element.

### Home and index pages

`/` lists the latest published entries of every collection that has pages, under the site's name. A collection whose URL pattern ends in `{slug}` has an index at the pattern without it (`/blog`, `/blog/page/2`, up to 500 pages of 20). An entry at that address replaces the index. Themes declare `index` or `index/<collection>`; the view carries a `list`.

### Markdown everywhere

Every public page answers `Accept: text/markdown`, the home, index and 404 pages included, from the same view as the HTML (ADR 0022).

### Redirects cannot leave the site

- **By hand** (table `redirects`): both ends are local paths, checked by the service and again by database constraints: one leading slash, no backslash, space or control character. No chains, so no loops. Paths the server answers itself cannot be redirected.
- **Automatic** (table `slug_history`): a database trigger records the old address of an entry when its published slug or locale changes, in the same transaction, whatever path made the change. A row names the entry, not a target: the target is computed when asked from where the entry is online then, so renaming twice never chains.
- Redirects are looked up only for a path that has no page, so they never hide one, and the target never comes from the request.

### Robots, sitemap, llms.txt

`robots.txt` states Content Signals (`search=yes, ai-train=no` by default, no preference on `ai-input`) and keeps crawlers out of the API, the admin and previews. The sitemap lists published entries that have a page, without those marked `noindex` or canonical elsewhere; past 45,000 it becomes an index of files. `llms.txt` names the 100 latest entries of each collection. The three are cached under the same tags as pages, and may be kept 5 minutes by others.

### Settings and permissions

The site's name, description, extra `llms.txt` text, the `llms.txt` switch and the Content Signals are one JSON document (table `site_settings`) with its own JSON Schema. Reading them and the redirects needs `settings.read`, writing `settings.manage`, which agent and MCP tokens can never hold (ADR 0016). Every write is audited in its transaction.

## Rejected options

- **SEO columns on entries:** they would need their own draft and published copies, revisions and permissions.
- **Storing redirect targets for renamed entries:** they chain on the second rename and go stale when the entry goes offline or the URL pattern changes.
- **Redirects to other sites:** useful for migrations, but the one field that would make an open redirect. To be decided if asked for, with its own permission.
- **Caching HTML pages in shared HTTP caches:** pages carry a per-request CSP nonce.

## Consequences

- Changing a collection's URL pattern redirects nothing: only slug and locale changes are recorded.
- A theme without an `index` template has no index pages.
- With several server instances, purges still reach one instance only (ADR 0044).

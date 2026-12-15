# 0076. Site search on PostgreSQL full text, with a vector hook that is off by default

- Status: Proposed
- Date: 2026-12-15
- Deciders: Olivier
- Target version: MVP
- Source: F-RECH-02, F-IA-05
- Refines: [0027](0027-search-postgresql-and-pgvector-bleve-or-meilisearch-ce.md), [0044](0044-publication-workflow-working-and-published-copies.md), [0013](0013-permission-and-token-model.md), [0012](0012-cache-and-invalidation-strategy.md)

## Context

F-RECH-02 asks for a public search over what is published: by keywords, tolerant of typos, faceted, and
by meaning when an embedding provider is configured. ADR 0027 chose PostgreSQL by default behind an
interface. F-IA-05 says that no data leaves the site unless the owner configured it, so the semantic part
cannot be a dependency: a site without an AI provider must search well and send nothing anywhere.
Search must never show a draft, a private field, or an entry the caller could not read.

## Decision

- **What is indexed.** The published copy of an entry (ADR 0044), never the working copy. Migration 0010
  adds `search_documents` (one row per published entry: the locale, the revision, a weighted `tsvector`
  of the whole entry, and a lowercased, unaccented text of the title and short fields for typos) and
  `search_fields` (one row per top-level field: its weight, text and `tsvector`). Titles weigh A, SEO
  fields and short strings B, the rest D. Structural keys, URLs, identifiers, dates and colours are not
  text and are left out.
- **Kept in step by the database.** A trigger on `entries` rewrites an entry's rows when its published
  copy, locale, collection or deletion changes, and removes them when it goes offline, is deleted, or
  asks for `seo.noindex`. Publishing, unpublishing, scheduled publication and deletion therefore need no
  application code, and the backfill of the migration indexes what was already published. The rows are a
  list of candidates, not the truth: every query joins the live entry and checks it is still online,
  not deleted and not past its `unpublish_at`, so a late or missing trigger cannot show a withdrawn page.
- **Language.** The locale of the entry picks a text-search configuration (`search_en`, `search_fr`, ...,
  `search_simple` for others) that puts `unaccent` before the stemmer, so "ete" finds "été". A request
  for a locale searches that locale only.
- **Ranking and facets.** `ts_rank_cd` with the field weights, then newest first. Facets are the number
  of results per collection, from the same predicate as the results. A snippet is the best passage of a
  field the caller may read, from `ts_headline`, returned as text and match fragments, never as markup.
- **Typo tolerance.** When no word matches and the text has 3 characters or more, the search falls back
  to trigram similarity (`pg_trgm`, `word_similarity`, threshold 0.45) on titles and short fields. The
  answer says it is approximate (`fuzzy`). It is skipped for collections where the caller has hidden
  fields, because the trigram text holds every short field.
- **Who sees what.** An anonymous visitor searches the collections that have a public page in the
  locale. A principal searches the collections where it holds `entries.read`, with the field rules
  (`HiddenFields`: a hidden field is left out of the index rows used, of the snippet and of the title)
  and the own-entries scope of ADR 0013 applied in SQL. Global content and menus are never searched.
- **The vector part is a hook.** `search.VectorSource` is an interface with no implementation in the
  core: `Service.Vectors` is nil, `mode=hybrid` then answers by keywords and says so, and nothing is
  sent anywhere. With a source, its candidate ids are fused with the keyword ranking by reciprocal rank
  fusion (k = 60) after being re-checked by the same live, permission and field rules (`Index.Lookup`).
  Migration 0010 does not create the `vector` extension. The pgvector adapter, and the choice of an
  embedding provider, belong to the AI work and need the owner's configuration (F-IA-05).
- **Entry points.** `GET /api/v1/search` (`q`, `collection`, `locale`, `mode`, `limit` up to 50, `offset`
  up to 500) and the page `/search` of the theme's `search` template (`q`, `collection`, `page`), a plain
  GET form that works without JavaScript. The page is `noindex, follow` and disallowed in `robots.txt`;
  the Markdown form is served too. Both go through one `search.Service`.
- **Cache.** The page cache is bypassed for `/search`, because its key is the path. The service keeps its
  own answers for 30 seconds (at most 500), keyed by request and caller, and drops them all when any
  content changes.
- **Rate limit.** 60 requests a minute per client with a burst of 20 (`RUBREL_SEARCH_RATE`; 0 turns it
  off), on `/search` and `/api/v1/search`, answered by a 429 problem with `Retry-After`. A client is its
  `RemoteAddr` (an IPv6 address by its /64), the table of clients is bounded at 10,000, and the idle ones
  are forgotten.
- **Extensions.** `pg_trgm` and `unaccent` are trusted extensions, created by the migration. The down
  migration drops what it made except the extensions, which other objects of the database may use. Test
  databases install them once in `public`, because a schema of its own would drop them with it.

## Consequences

- Storage. Per-field rows keep the text twice. With 10,000 entries of about 8.8 kB of text, the search
  tables take about 214 MB against 126 MB for `entries` (see `docs/MEASUREMENTS.md`). Weights and
  snippets per field are what this buys. Keeping only the document row would halve it and lose the
  field rules for snippets and restricted callers.
- The roadmap spoke of one search `tsvector` on `entries`; this is a deliberate deviation, for the
  field rules and for leaving the hot table alone.
- Writes cost more: publishing an entry rewrites its search rows in the same transaction (the 10,000
  inserts of the measurements, indexing included, took 28 s: about 3 ms an entry).
- Behind a reverse proxy every visitor has the proxy's address, so they share one bucket until the
  server learns which proxy to trust. Until then, set `RUBREL_SEARCH_RATE` high or rate-limit at the proxy.
- The entry palette of the admin stays on its own query (published and draft entries). A search over
  drafts for editors is a different feature; this one is published only.
- Typo tolerance covers titles and short fields only; a misspelled word of a body is not found.
- In hybrid mode the total is approximate: it counts keyword matches.
- Search is not in the capability registry or the MCP tools yet; an agent can use the API route.

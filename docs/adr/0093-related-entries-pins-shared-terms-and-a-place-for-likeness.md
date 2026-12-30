# 0093. Related entries: pins, shared terms, and a place for likeness

- Status: Proposed
- Date: 2026-12-27
- Deciders: Olivier
- Target version: v1.0
- Source: F-RECH-03, F-CONT-06, F-CONT-08; ADR 0002, 0011, 0012, 0013, 0044, 0051, 0055, 0091
- Migration: none

## Context

F-RECH-03 asks for related entries, turned on per collection: manual links first, then shared
classifications, then similarity, with pinning and exclusion by the editor. Similarity needs embeddings,
whose provider, cost and storage the owner has not decided. The first two need none of that.

## Decision

**Turned on per collection.** `related` on a collection (its settings, next to `classification`), off by
default. Off, nothing is computed and nothing is shown; what editors chose is kept. Menus and global
content cannot turn it on.

**An editor's choices are content.** They are stored in the entry's data under `_related`:
`{"pinned": [ids], "excluded": [ids]}`, checked by `core/content/related.schema.json`, as `seo` is
(ADR 0051). So they are revised, autosaved, compared, restricted by field rules, and reach the public with
the next publication: a table of their own would have let a pin change a page online without the permission to
publish. The key starts with an underscore because a model may have a field named `related`, and no field
can start with one.

**A manual link and a pin are the same thing**: the ordered `pinned` list, at most 20 entries of any
collection of entries. A pin is a reference: a write checks that it exists and that the writer may read
it, it shows in "used in", and deleting a pinned entry asks first. An exclusion (at most 100) is not one.

**Order.** Pins, in their order; then the entries of the same collection and language that share at least
one term, the most distinct terms first, then the most recently changed; then likeness, when there is a
ranker. Each step only fills the places the one before left: the lists are not fused, since the
specification orders them.

- A term is an entry of a classification held by a top-level reference field, whichever field holds it.
  The `parent` of a term in a tree is its place, not a term, and a term does not stand for its ancestors.
- Translations are compared by group (ADR 0091). A term counts once whatever its language, a pin shows in
  the language of the entry when it has a translation in it, and excluding an entry excludes its
  translations. So a translation, which starts as a copy of the data, keeps meaningful choices.
- The ranking reads the existing GIN indexes on both copies by containment, so there is no migration.

**Likeness has a place, not an implementation.** `content.RelatedRanker` takes the entry, the groups to
leave out and a limit, and returns IDs, best first; `content.WithSimilarEntries` plugs one in. Its answers
are candidates: the service reads each one again (collection, language, exclusions, published copy,
permissions). It runs while a page is built, so it must read vectors computed beforehand and never call a
provider. Embeddings, their migration and the choice of a provider are lane O and stay the owner's.

**Permissions.** The list is what the caller may read: collections, own scope, published copies for a
public token. A classification field hidden from the caller does not rank, and hidden choices do not
apply: the list never tells what a field rule hides.

**API.** `GET /api/v1/collections/{collection}/entries/{id}/related?limit=6` (at most 20) returns, for
each entry, its title, whether it is online, `reason` (`pinned`, `terms` or `similar`) and `shared_terms`.
Writing the choices is writing the entry: no other route, and AI only does it in drafts.

**Pages.** Only published entries that have a page are shown, in every mode: the preview of a draft applies
the draft's choices to what is online. The page carries the cache tags of its collection, and of each pin
and term whether shown or not, so that publishing an offline pin renews it.

## Consequences

- Publishing an entry already purges the pages of its collection (ADR 0012), so no page shows a stale
  ranking.
- A term held by most of a large collection makes the ranking read all of those entries. Pages are cached;
  the API is not. A stored count per term would be the answer if a site needs one.
- Every term weighs the same. Weighing a rare term more is a change to one query.
- Turning the setting on needs the permission to change the schema, as every collection setting.

## Alternatives considered

- **A table of relations.** Reverse links would be faster, but it would need its own revisions, publication,
  autosave and rules.
- **Candidates from every collection.** An article would be followed by products that share a term. Pins
  already cross collections; an option per collection can come later.
- **Fusing the ranks** (as ADR 0076 does for search). It would let likeness overtake a shared term.

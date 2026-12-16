# 0091. Multilingual content: site locales, translation groups, shared fields and URLs per locale

- Status: Proposed
- Date: 2026-12-16
- Source: F-I18N-01, F-CONT-05, F-SEO-01; `docs/specs/Technical.md` ("Multilingual"); ADR 0044, 0051, 0055, 0088

## Context

Entries already carry a locale and slugs are unique per locale. Nothing says which languages a site
has, which entries translate each other, or where a translated page lives. A site with one language
must behave exactly as before. Machine and assisted translation are out of this decision.

## Decision

### Locales of a site

A JSON document `{"default": "fr", "others": ["en"]}`, checked by `core/content/locales.schema.json`,
stored in `site_settings` under `locales`. Without it the site has one language, `en`. Reading it takes
a signed-in caller (editors need it), writing it `settings.manage`. A change is audited, published as
the event `site.locales_changed` and purges every page. Two changes are refused, because they would take
pages away without saying so: removing a language that still has entries, and changing the default
language while entries of the old one are online.

### Translation groups

Entries that translate each other share `entries.translation_group` (migration 0023), one entry per
locale. The column is null until an entry is first translated, and the group of an ungrouped entry is its
own ID, so adding the column writes no row. An entry that has a group keeps its locale.

A translation is made from an existing entry: a draft copy of its working copy, in another language of
the site, needing `create` on the collection. It is a capability (`<collection>.createTranslation`),
registered only on a multilingual site. Menus and globals are translated the same way.

### Shared fields

A field is translatable unless its model says `shared` ("same in every language"), top-level fields only.
When a save changes a shared field, the new value is written to the working copy of every translation, in
the same transaction, with a revision and an audit line each. Published copies never change: each
translation goes online when someone publishes it (ADR 0044). Only the fields that this save changed are
copied, so marking a field as shared overwrites nothing until it is next edited.

The whole save is refused, and nothing is written, when:

- a translation could not take the value (it would no longer validate, or a locked block would change);
- the caller may not update a translation (a grant limited to its own entries);
- the write requires a draft (AI) and a translation is not one;
- a translation changed since it was read (409).

Someone editing a translation at that moment gets the usual conflict notice on their next autosave.
The `parent` field of a tree is never copied.

### URLs

The default language keeps its addresses. Another configured language is under `/<locale>`: `/fr`,
`/fr/blog`, `/fr/blog/bonjour`, `/fr/search`. A URL pattern that names `{locale}` is used as written,
as before. An entry in a language the site does not list has a page only under a `{locale}` pattern,
as before. Menus, globals, term lists and links resolve in the language of the page, falling back to the
default language.

### Search engines

A page with published translations carries `hreflang` alternates, itself included, and `x-default` for
the default language; the sitemap carries the same as `xhtml:link`. A translation marked `noindex` or
canonical elsewhere is not an alternate. Alternates are absolute and written only with a configured
site URL (ADR 0051). On a one-language site the head and the sitemap are unchanged.

## Rejected options

- **One entry with per-locale values in `data`:** every validation, revision, permission and published
  copy would need a locale dimension.
- **A language prefix on the default language too:** it moves every address of an existing site.
- **Copying all shared fields on every save:** it silently overwrites translations that differed before
  the field was marked.

## Consequences

- A site whose content was written in another language than `en` but stored as `en` must keep `en` in
  its languages. Changing the language of existing entries in bulk is not provided.
- Translations are not marked out of date when their source changes.
- With several instances, a purge still reaches one instance only (ADR 0044).
- The admin interface itself stays in English.

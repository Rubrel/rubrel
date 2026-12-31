# 0103. The admin in French, translations out of date, and a language switcher in themes

- Status: Proposed
- Date: 2026-12-30
- Deciders: prepared under a delegation of the owner ("decide in the interest of users, security, reliability and
  quality"), for Olivier to accept or change
- Target version: v1.0
- Source: F-I18N-01; ADR 0036, 0079, 0086, 0091
- Amends: [0091](0091-multilingual-content-locales-translation-groups-and-urls.md) (its last two consequences)
- Migration: 0028 (part 2 only)

## Context

ADR 0091 left three gaps: the admin speaks English only, nothing says that a translation is behind its source, and
the themes give readers no way to change language. The admin's messages are in about forty small catalogs, each in the
chunk of the screen that shows it, and the size budgets of those chunks are nearly spent.

## Decision

### 1. The admin's language

- **French is one lazy chunk** (`admin/src/i18n/fr.ts`), fetched only by its readers, before the admin's own code.
  English readers download nothing more than the code that chooses, about 0.4 kB.
- **Messages are looked up by their English text**, as gettext does, in the one function that formats them. No screen
  changes and no chunk grows. The editor's catalog, which has keys in one file, is translated by key. A word that needs
  two translations gets two English wordings: the WordPress report now says "Found at the source" where it said "Read".
- **Which language**: the one chosen on the profile screen, kept in this browser, else the first language of the browser
  that the admin has, else English. It covers the sign-in screen too, where no account is known yet. `<html lang>`
  follows, and dates are written in the reader's own variant (`fr-CA`). When the French chunk does not load, the
  admin stays in English and says so in `lang`.
- **Not stored on the account.** A column would add a migration and a round trip before the first screen, to spare a
  person one click per browser. It can be added later behind the same function.
- The core's own schemas (SEO, site settings, core blocks) and the contextual help (`core/help/catalog/fr.json`) are
  translated. The titles of a site's model, of a theme and of a module are shown as their authors wrote them.
- **Gate**: a test reads every message from the source and fails when one has no French, when a French one is no longer
  used, or when placeholders differ. A pull request that adds an English message adds its French.

### 2. Translations out of date

A translation is **out of date** when a field that is translated changed in its source after the translation's own text
was last written. The source is the entry the others were made from (the one whose ID is the group's).

- Comparing `updated_at` is wrong: copying a shared field and rewriting entries after a change of the model touch
  every translation, and would clear the mark. Migration 0028 adds the nullable `entries.text_changed_at`, set
  only when a save of the entry itself changes a field that is not shared, on an entry that has translations. The place
  in a tree and the related entries, which are IDs, do not count. Without a value the creation
  date counts, so nothing is marked at the upgrade.
- The mark is information: it blocks nothing, and only those who may read drafts get it, since it speaks of drafts.
- When the source is deleted, there is no mark.
- The entry list of a site with several languages can be narrowed to one language.

### 3. Language switcher in themes

The view of a page lists the versions a reader can go to, with the language's own name, its address and which one is
shown. Unlike `hreflang`, it keeps a version marked `noindex` or canonical elsewhere: that wish is for search
engines. A page without a version in a language gives no link for it. A site with one language has no list, and its pages
do not change.

## Rejected options

- **A key for each message of each screen**: more precise, but it changes every catalog and every chunk for the few words
  that differ, and makes each parallel change conflict.
- **One French file per screen**: forty more requests, for a saving that only the first visit would see.
- **Hiding the untranslated**: showing the English text is better than a key or nothing.

## Consequences

- What the server writes stays in English: the details of refused requests, the names of capabilities in the palette,
  the reasons of a refused model change, audit actions. Translating them is a change of the API's contract.
- A translator clears the mark by changing the translation. When the change of the source calls for none, the mark stays:
  a "still right" action is left for later.
- Assisted translation waits for the AI layer.

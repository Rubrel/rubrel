-- Translations of an entry (F-I18N-01, ADR 0091): the entries that translate each other share a group.
-- The column is null until an entry is first translated (its group is then its own ID), so adding it
-- writes no row and takes only the brief lock of the ALTER.
ALTER TABLE entries ADD COLUMN translation_group uuid;

-- One translation per language. Every row holds null here, so the build reads a constant column: the
-- table is locked against writes for as long as it takes to read it once.
CREATE UNIQUE INDEX entries_translation_key ON entries (translation_group, locale)
    WHERE translation_group IS NOT NULL AND deleted_at IS NULL;

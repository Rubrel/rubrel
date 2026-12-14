-- Reverting loses the revision history and every published copy; the working copies stay.
ALTER TABLE entries
    DROP CONSTRAINT entries_published_copy,
    DROP CONSTRAINT entries_scheduled,
    DROP COLUMN author_id,
    DROP COLUMN revision,
    DROP COLUMN published_revision,
    DROP COLUMN published_schema_version,
    DROP COLUMN published_slug,
    DROP COLUMN published_locale,
    DROP COLUMN published_data,
    DROP COLUMN published_at,
    DROP COLUMN scheduled_revision,
    DROP COLUMN publish_at,
    DROP COLUMN unpublish_at,
    DROP COLUMN scheduled_by_kind,
    DROP COLUMN scheduled_by_id;
DROP TABLE entry_revisions;

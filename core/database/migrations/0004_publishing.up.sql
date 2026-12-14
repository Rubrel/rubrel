-- The publication workflow (F-EDIT-03, F-EDIT-04; ADR 0044). An entry keeps two copies: the working
-- copy (slug, locale, data), which every write changes, and the published copy, which only a publish
-- transition changes and which is all the public ever reads.

CREATE TABLE entry_revisions (
    entry_id       uuid NOT NULL REFERENCES entries (id) ON DELETE CASCADE,
    number         integer NOT NULL CHECK (number > 0),
    schema_version integer NOT NULL,
    slug           text NOT NULL,
    locale         text NOT NULL,
    data           jsonb NOT NULL,
    reason         text NOT NULL CHECK (reason IN ('create', 'update', 'restore', 'autosave')),
    -- The revision an autosave was made from.
    based_on       integer,
    -- Who wrote it, as in the audit log: AI authorship stays visible per revision (ADR 0024).
    author_kind    text NOT NULL CHECK (author_kind IN ('user', 'token', 'agent')),
    author_id      text NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (entry_id, number)
);

-- One autosave per author and entry, overwritten in place.
CREATE UNIQUE INDEX entry_revisions_autosave_key ON entry_revisions (entry_id, author_kind, author_id)
    WHERE reason = 'autosave';

ALTER TABLE entries
    -- The user who created the entry, for the own scope of permissions (ADR 0013).
    ADD COLUMN author_id                text NOT NULL DEFAULT '',
    -- The revision the working copy matches.
    ADD COLUMN revision                 integer NOT NULL DEFAULT 1,
    ADD COLUMN published_revision       integer,
    ADD COLUMN published_schema_version integer,
    ADD COLUMN published_slug           text,
    ADD COLUMN published_locale         text,
    ADD COLUMN published_data           jsonb,
    ADD COLUMN published_at             timestamptz,
    -- The revision approved when the publication was scheduled: later edits do not go live with it.
    ADD COLUMN scheduled_revision       integer,
    ADD COLUMN publish_at               timestamptz,
    ADD COLUMN unpublish_at             timestamptz,
    ADD COLUMN scheduled_by_kind        text CHECK (scheduled_by_kind IN ('user', 'token', 'agent')),
    ADD COLUMN scheduled_by_id          text;

INSERT INTO entry_revisions (entry_id, number, schema_version, slug, locale, data, reason, author_kind, author_id, created_at)
SELECT id, 1, schema_version, slug, locale, data, 'create', 'user', 'migration', updated_at FROM entries;

-- Nothing could schedule an entry before this migration, so a scheduled one has no date to honour.
UPDATE entries SET status = 'draft' WHERE status = 'scheduled';
UPDATE entries
SET published_revision = 1, published_schema_version = schema_version, published_slug = slug,
    published_locale = locale, published_data = data, published_at = updated_at
WHERE status = 'published';

ALTER TABLE entries
    ADD CONSTRAINT entries_published_copy CHECK (
        num_nonnulls(published_revision, published_schema_version, published_slug, published_locale,
                     published_data, published_at) IN (0, 6)),
    ADD CONSTRAINT entries_scheduled CHECK (
        (status = 'scheduled') = (publish_at IS NOT NULL) AND (publish_at IS NULL) = (scheduled_revision IS NULL));

CREATE UNIQUE INDEX entries_published_slug_key ON entries (collection_id, published_locale, published_slug)
    WHERE published_revision IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX entries_published_data_idx ON entries USING gin (published_data jsonb_path_ops)
    WHERE published_revision IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX entries_publish_due_idx ON entries (publish_at) WHERE publish_at IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX entries_unpublish_due_idx ON entries (unpublish_at) WHERE unpublish_at IS NOT NULL AND deleted_at IS NULL;

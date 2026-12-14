DELETE FROM schema_definitions WHERE kind = 'fieldset';

ALTER TABLE schema_definitions
    DROP CONSTRAINT schema_definitions_kind_check,
    ADD CONSTRAINT schema_definitions_kind_check CHECK (kind IN ('collection'));

ALTER TABLE schema_revisions
    DROP COLUMN author_kind,
    DROP COLUMN author_id;

-- A migrated revision stays in the history as an ordinary update.
UPDATE entry_revisions SET reason = 'update' WHERE reason = 'migration';

ALTER TABLE entry_revisions
    DROP CONSTRAINT entry_revisions_reason_check,
    ADD CONSTRAINT entry_revisions_reason_check
        CHECK (reason IN ('create', 'update', 'restore', 'autosave'));

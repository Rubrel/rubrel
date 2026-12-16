-- Content modelling (F-CONT-01 to F-CONT-09, ADR 0050). Field sets are definitions of their own, a
-- schema revision names who made it, and a content migration leaves a revision on each entry it rewrites.

ALTER TABLE schema_definitions
    DROP CONSTRAINT schema_definitions_kind_check,
    ADD CONSTRAINT schema_definitions_kind_check CHECK (kind IN ('collection', 'fieldset'));

ALTER TABLE schema_revisions
    -- The actor of the change, as in the audit log; empty for revisions written before.
    ADD COLUMN author_kind text NOT NULL DEFAULT '',
    ADD COLUMN author_id   text NOT NULL DEFAULT '';

ALTER TABLE entry_revisions
    DROP CONSTRAINT entry_revisions_reason_check,
    ADD CONSTRAINT entry_revisions_reason_check
        CHECK (reason IN ('create', 'update', 'restore', 'autosave', 'migration'));

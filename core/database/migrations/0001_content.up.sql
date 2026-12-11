-- Collections, their versioned JSON Schema and their entries (docs/specs/Technical.md, "Data model";
-- ADR 0002 and 0003). Later definition kinds (blueprints, field sets, globals...) reuse these tables.

CREATE TABLE schema_definitions (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind            text NOT NULL CHECK (kind IN ('collection')),
    handle          text NOT NULL,
    name            text NOT NULL,
    -- Kind-specific settings; for a collection: url_pattern, icon, sort (F-CONT-01).
    settings        jsonb NOT NULL DEFAULT '{}',
    current_version integer NOT NULL CHECK (current_version > 0),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (kind, handle)
);

-- One row per schema version, holding the full schema rather than a diff: entries are validated
-- against the exact version they were written with, and undo republishes an old version (F-CONT-09).
CREATE TABLE schema_revisions (
    definition_id bigint NOT NULL REFERENCES schema_definitions (id) ON DELETE CASCADE,
    version       integer NOT NULL CHECK (version > 0),
    schema        jsonb NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (definition_id, version)
);

CREATE TABLE entries (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    collection_id  bigint NOT NULL,
    schema_version integer NOT NULL,
    slug           text NOT NULL,
    locale         text NOT NULL,
    status         text NOT NULL DEFAULT 'draft'
                   CHECK (status IN ('draft', 'in_review', 'scheduled', 'published', 'archived')),
    data           jsonb NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    deleted_at     timestamptz,
    -- The schema version an entry was validated against must exist in the collection's history.
    FOREIGN KEY (collection_id, schema_version) REFERENCES schema_revisions (definition_id, version)
);

CREATE UNIQUE INDEX entries_slug_key ON entries (collection_id, locale, slug) WHERE deleted_at IS NULL;
CREATE INDEX entries_collection_created_idx ON entries (collection_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX entries_data_idx ON entries USING gin (data jsonb_path_ops);

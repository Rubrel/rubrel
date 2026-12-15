-- WordPress import (F-IMP-01, F-IMP-02, ADR 0084): the runs, with their report, and the map from what
-- WordPress calls an item to what Rubrel made of it, which is what makes a second run change nothing.

CREATE TABLE import_runs (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    source_kind text NOT NULL CHECK (source_kind IN ('wxr', 'rest')),
    -- The host of the WordPress site: a source is the same one whichever way it is read.
    site        text NOT NULL CHECK (site <> ''),
    dry_run     boolean NOT NULL,
    status      text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'done', 'failed', 'interrupted')),
    -- What was asked: the mapping of types and taxonomies to collections, the locale. Never a credential.
    options     jsonb NOT NULL DEFAULT '{}',
    report      jsonb NOT NULL DEFAULT '{}',
    -- Why a run failed, in a few words.
    error       text NOT NULL DEFAULT '',
    started_by  text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);
CREATE INDEX import_runs_created_idx ON import_runs (created_at DESC);

-- One row per source item and what it became. A dry run writes none.
CREATE TABLE import_items (
    site        text NOT NULL,
    -- 'item' is a post, page or custom post; 'term' a category, tag or custom term; 'media' a file.
    kind        text NOT NULL CHECK (kind IN ('item', 'term', 'media')),
    source_id   text NOT NULL,
    -- An entry or an asset.
    target_id   text NOT NULL,
    collection  text NOT NULL DEFAULT '',
    -- Tells whether the source changed since: never used to overwrite what editors did.
    fingerprint text NOT NULL DEFAULT '',
    run_id      uuid REFERENCES import_runs (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (site, kind, source_id)
);

-- The permission to import (ADR 0084, amending ADR 0013). The technical administrator is unrestricted
-- and already has it; the site administrator receives it here.
INSERT INTO permissions (role_id, permission, scope)
SELECT r.id, 'imports.manage', 'all' FROM roles r WHERE r.handle = 'site_admin'
ON CONFLICT DO NOTHING;

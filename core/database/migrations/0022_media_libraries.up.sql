-- Media libraries, smart collections, near-duplicates and rights alerts (F-MED-02, F-MED-05, F-MED-06; ADR 0090).
CREATE TABLE media_libraries (
    handle     text PRIMARY KEY CHECK (handle <> ''),
    name       text NOT NULL CHECK (name <> ''),
    -- The metadata blueprint: the fields of a content model, and the JSON Schema compiled from them.
    fields     jsonb NOT NULL DEFAULT '[]',
    schema     jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO media_libraries (handle, name) VALUES ('default', 'Main library');
-- Every file written before this migration belongs to the default library.
ALTER TABLE assets ADD CONSTRAINT assets_library_fkey FOREIGN KEY (library) REFERENCES media_libraries (handle);
CREATE INDEX assets_library_idx ON assets (library, created_at DESC, id DESC);

-- A smart collection is a saved search: it holds no file, only what to look for.
CREATE TABLE media_searches (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL CHECK (name <> ''),
    filter     jsonb NOT NULL,
    created_by text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

-- The 64-bit difference hash of an image, NULL for other files, for images too flat to tell apart and for
-- files uploaded before.
ALTER TABLE assets ADD COLUMN perceptual_hash bigint;
-- The expiry date the last rights alert was sent for: a new date alerts again, the same one never twice.
ALTER TABLE assets ADD COLUMN alerted_for date;

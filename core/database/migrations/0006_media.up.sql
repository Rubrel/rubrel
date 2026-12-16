-- The media library (docs/specs/Technical.md, "Data model"; F-MED-01, F-MED-03, F-MED-06; ADR 0049).
-- The files themselves are in the media storage; a row describes one of them.
CREATE TABLE assets (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    -- The media library the file belongs to; one until F-MED-02.
    library     text NOT NULL DEFAULT 'default',
    filename    text NOT NULL,
    -- Sniffed from the content, never taken from the client.
    mime_type   text NOT NULL,
    size        bigint NOT NULL CHECK (size > 0),
    sha256      text NOT NULL,
    storage_key text NOT NULL UNIQUE,
    -- Zero for a file that is not an image.
    width       integer NOT NULL DEFAULT 0 CHECK (width >= 0),
    height      integer NOT NULL DEFAULT 0 CHECK (height >= 0),
    focal_x     double precision NOT NULL DEFAULT 0 CHECK (focal_x BETWEEN 0 AND 1),
    focal_y     double precision NOT NULL DEFAULT 0 CHECK (focal_y BETWEEN 0 AND 1),
    crops       jsonb NOT NULL DEFAULT '{}',
    alt         text NOT NULL DEFAULT '',
    credit      text NOT NULL DEFAULT '',
    license     text NOT NULL DEFAULT '',
    expires_on  date,
    -- The fields of the library's metadata blueprint (F-MED-02) and provenance records (ADR 0024).
    data        jsonb,
    provenance  jsonb,
    uploaded_by text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX assets_created_idx ON assets (created_at DESC, id DESC);
CREATE INDEX assets_expires_idx ON assets (expires_on) WHERE expires_on IS NOT NULL;
CREATE INDEX assets_sha256_idx ON assets (sha256);

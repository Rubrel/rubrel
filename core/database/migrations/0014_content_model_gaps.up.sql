-- Manual and tree order of entries (F-CONT-01, ADR 0078).
--
-- A constant default is stored in the catalog, not written to every row (PostgreSQL 11 and later), so
-- adding the column neither rewrites nor scans a populated table: only the brief lock of the ALTER.
-- 2147483647 is "no position yet": entries nobody placed come after the ones somebody did, oldest first.
ALTER TABLE entries ADD COLUMN sort_position integer NOT NULL DEFAULT 2147483647;

-- The order of a manual collection. Every entry holds the default at this point, so the build reads a
-- constant column: the table is locked against writes for as long as it takes to read it once.
CREATE INDEX entries_collection_position_idx ON entries (collection_id, sort_position, created_at, id)
    WHERE deleted_at IS NULL;

-- The indexes of the fields marked "indexed" (F-CONT-05) are not created here: they follow the
-- collections' schemas, so the application creates them with CREATE INDEX CONCURRENTLY, which cannot
-- run in this transaction. Their names start with entries_ix_ (ADR 0078); the down script removes them.

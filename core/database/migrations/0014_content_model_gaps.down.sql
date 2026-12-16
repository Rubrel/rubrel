-- The indexes the application created for indexed fields (ADR 0078): found by their name prefix.
DO $$
DECLARE
    stale record;
BEGIN
    FOR stale IN
        SELECT schemaname, indexname FROM pg_indexes
        WHERE schemaname = current_schema() AND indexname LIKE 'entries\_ix\_%'
    LOOP
        EXECUTE format('DROP INDEX %I.%I', stale.schemaname, stale.indexname);
    END LOOP;
END
$$;
DROP INDEX entries_collection_position_idx;
ALTER TABLE entries DROP COLUMN sort_position;

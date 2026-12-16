ALTER TABLE assets DROP COLUMN alerted_for;
ALTER TABLE assets DROP COLUMN perceptual_hash;
DROP TABLE media_searches;
DROP INDEX assets_library_idx;
ALTER TABLE assets DROP CONSTRAINT assets_library_fkey;
DROP TABLE media_libraries;

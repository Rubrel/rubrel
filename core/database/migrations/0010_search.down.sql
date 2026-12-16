-- The extensions stay: dropping them would break whatever else of the database uses them.
DROP TRIGGER entries_search_update ON entries;
DROP TRIGGER entries_search_insert ON entries;
DROP FUNCTION search_sync();
DROP TABLE search_fields;
DROP TABLE search_documents;
DROP AGGREGATE search_vector_agg(tsvector);
DROP FUNCTION search_text(jsonb, integer);
DROP FUNCTION search_config(text);
DROP TEXT SEARCH CONFIGURATION search_en;
DROP TEXT SEARCH CONFIGURATION search_fr;
DROP TEXT SEARCH CONFIGURATION search_de;
DROP TEXT SEARCH CONFIGURATION search_es;
DROP TEXT SEARCH CONFIGURATION search_it;
DROP TEXT SEARCH CONFIGURATION search_pt;
DROP TEXT SEARCH CONFIGURATION search_nl;
DROP TEXT SEARCH CONFIGURATION search_simple;

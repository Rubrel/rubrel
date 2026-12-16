DROP INDEX entries_published_at_idx;
DROP TABLE site_settings;
DROP TRIGGER entries_remember_published_slug ON entries;
DROP FUNCTION remember_published_slug;
DROP TABLE slug_history;
DROP TABLE redirects;

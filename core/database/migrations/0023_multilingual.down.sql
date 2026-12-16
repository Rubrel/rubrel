DROP INDEX entries_translation_key;
ALTER TABLE entries DROP COLUMN translation_group;
DELETE FROM site_settings WHERE key = 'locales';

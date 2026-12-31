-- When the translated text of an entry was last written (F-I18N-01, ADR 0103), to tell which translations
-- are behind their source. Null until a save changes it: the creation date counts then, so the column
-- writes no row and marks nothing.
ALTER TABLE entries ADD COLUMN text_changed_at timestamptz;

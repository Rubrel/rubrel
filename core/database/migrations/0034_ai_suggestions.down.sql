-- The revisions AI wrote go back to the person who approved them, which is who the audit log names.
UPDATE entry_revisions r SET author_kind = 'user', author_id = s.decided_by
    FROM ai_suggestions s WHERE r.author_kind = 'ai' AND s.id::text = r.author_id;
UPDATE entry_revisions SET author_kind = 'user', author_id = 'system' WHERE author_kind = 'ai';
ALTER TABLE entry_revisions DROP CONSTRAINT entry_revisions_author_kind_check,
    ADD CONSTRAINT entry_revisions_author_kind_check CHECK (author_kind IN ('user', 'token', 'agent'));
DROP TABLE ai_suggestions;
ALTER TABLE ai_jobs DROP COLUMN base;

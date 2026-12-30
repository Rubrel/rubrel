-- What AI proposes, for a person to approve (F-IA-02, F-IA-04, F-IA-09, ADR 0099).

-- What the thing held when the task was asked: an approval that would replace something else is refused.
ALTER TABLE ai_jobs ADD COLUMN base jsonb NOT NULL DEFAULT '{}';

CREATE TABLE ai_suggestions (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id        uuid REFERENCES ai_jobs (id) ON DELETE SET NULL,
    task          text NOT NULL,
    target        text NOT NULL,
    provider_name text NOT NULL,
    model         text NOT NULL,
    before        jsonb NOT NULL,
    after         jsonb NOT NULL,
    -- "superseded" by a newer one of the same task; "stale" when what it would replace had changed.
    status        text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'superseded', 'stale')),
    requested_by  text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    decided_by    text NOT NULL DEFAULT '',
    decided_at    timestamptz
);
CREATE UNIQUE INDEX ai_suggestions_pending_key ON ai_suggestions (task, target) WHERE status = 'pending';
CREATE INDEX ai_suggestions_target_idx ON ai_suggestions (target, created_at DESC);

-- A revision that applies a suggestion is written by AI; its author is the suggestion.
ALTER TABLE entry_revisions DROP CONSTRAINT entry_revisions_author_kind_check,
    ADD CONSTRAINT entry_revisions_author_kind_check CHECK (author_kind IN ('user', 'token', 'agent', 'ai'));

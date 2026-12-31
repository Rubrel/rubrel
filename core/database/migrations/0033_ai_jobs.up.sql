-- What AI may do and spend, the work it is given, and what each call used (F-IA-01, F-IA-04, ADR 0098).

-- One document: the provider of each task, the monthly limits and the prices. No row: no task is on.
CREATE TABLE ai_settings (
    id         boolean PRIMARY KEY DEFAULT true CHECK (id),
    data       jsonb NOT NULL CHECK (jsonb_typeof(data) = 'object'),
    version    integer NOT NULL CHECK (version > 0),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ai_jobs (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    task            text NOT NULL,
    -- What the task is about, written like an audit target: "assets/<id>", "entries/<collection>/<id>".
    target          text NOT NULL,
    provider_id     uuid REFERENCES ai_providers (id) ON DELETE SET NULL,
    provider_name   text NOT NULL,
    model           text NOT NULL,
    status          text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'done', 'failed', 'cancelled')),
    -- What is sent, as the person who asked could read it. Emptied when the job ends.
    material        jsonb NOT NULL DEFAULT '{}',
    result          jsonb,
    reason          text NOT NULL DEFAULT '',
    requested_by    text NOT NULL,
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    locked_until    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    ended_at        timestamptz
);
-- Asking twice for the same thing gives the job under way.
CREATE UNIQUE INDEX ai_jobs_open_key ON ai_jobs (task, target) WHERE status IN ('queued', 'running');
CREATE INDEX ai_jobs_due_idx ON ai_jobs (next_attempt_at) WHERE status IN ('queued', 'running');
CREATE INDEX ai_jobs_created_idx ON ai_jobs (created_at DESC);

-- One row per request, written before it leaves with the most it can use, then corrected with what it used.
-- The monthly limits are checked against these rows, so they outlive the job.
CREATE TABLE ai_calls (
    id            uuid PRIMARY KEY,
    job_id        uuid REFERENCES ai_jobs (id) ON DELETE SET NULL,
    task          text NOT NULL,
    target        text NOT NULL,
    provider_name text NOT NULL,
    model         text NOT NULL,
    -- "reserved" until the answer, and for ever when the server stopped meanwhile; "unsure" when no answer came.
    state         text NOT NULL DEFAULT 'reserved' CHECK (state IN ('reserved', 'settled', 'unsure')),
    input_tokens  bigint NOT NULL CHECK (input_tokens >= 0),
    output_tokens bigint NOT NULL CHECK (output_tokens >= 0),
    -- Millionths of the site's currency, from the prices the administrator entered.
    cost_micros   bigint NOT NULL CHECK (cost_micros >= 0),
    called_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ai_calls_called_idx ON ai_calls (called_at);
CREATE INDEX ai_calls_job_idx ON ai_calls (job_id);

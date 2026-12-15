-- Signed webhooks (ADR 0077): where to tell, about what, and what was told.

CREATE TABLE webhooks (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text NOT NULL CHECK (name <> ''),
    url         text NOT NULL CHECK (url <> ''),
    -- The events asked for ("entry.published"); the receiver gets nothing else.
    events      text[] NOT NULL CHECK (cardinality(events) > 0),
    -- The collections whose entries are told about; none means every collection.
    collections text[] NOT NULL DEFAULT '{}',
    enabled     boolean NOT NULL DEFAULT true,
    -- The signing secret, sealed with the server's key: the signature needs it back, so it is not a
    -- hash. It is shown once, when it is made, and never read out again; the prefix tells secrets apart.
    secret        bytea NOT NULL,
    secret_prefix text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- One row per event and webhook: the queue and the log. The body is fixed when the event happens, so
-- every attempt sends the same bytes, and only the signature's timestamp changes.
CREATE TABLE webhook_deliveries (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    webhook_id      uuid NOT NULL REFERENCES webhooks (id) ON DELETE CASCADE,
    event           text NOT NULL,
    payload         jsonb NOT NULL,
    status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'delivered', 'failed')),
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    -- A worker that took the row holds it until then, so a crash gives it back.
    locked_until    timestamptz,
    response_status integer,
    duration_ms     integer,
    -- Why the last attempt failed, in a few words: never the receiver's answer.
    error           text NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now(),
    attempted_at    timestamptz,
    delivered_at    timestamptz
);
CREATE INDEX webhook_deliveries_due_idx ON webhook_deliveries (next_attempt_at) WHERE status = 'pending';
CREATE INDEX webhook_deliveries_webhook_idx ON webhook_deliveries (webhook_id, created_at DESC);
CREATE INDEX webhook_deliveries_created_idx ON webhook_deliveries (created_at);

-- The permission to manage webhooks (ADR 0077, amending ADR 0013). The technical administrator is
-- unrestricted and already has it; the site administrator receives it here.
INSERT INTO permissions (role_id, permission, scope)
SELECT r.id, 'webhooks.manage', 'all' FROM roles r WHERE r.handle = 'site_admin'
ON CONFLICT DO NOTHING;

-- Admin sessions (ADR 0046): a personal API token is exchanged for a short-lived session. Only the
-- SHA-256 of the session secret is stored. A session never outlives its token: deleting the token
-- deletes its sessions, and revocation, expiry and restrictions are re-checked on every request.

CREATE TABLE sessions (
    hash         bytea PRIMARY KEY CHECK (octet_length(hash) = 32),
    token_id     uuid NOT NULL REFERENCES api_tokens (id) ON DELETE CASCADE,
    created_at   timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL,
    expires_at   timestamptz NOT NULL
);

CREATE INDEX sessions_token_idx ON sessions (token_id);
CREATE INDEX sessions_expires_idx ON sessions (expires_at);

-- A failed sign-in has no actor: the log records it as anonymous.
ALTER TABLE audit_log DROP CONSTRAINT audit_log_actor_kind_check,
    ADD CONSTRAINT audit_log_actor_kind_check CHECK (actor_kind IN ('user', 'token', 'agent', 'anonymous'));

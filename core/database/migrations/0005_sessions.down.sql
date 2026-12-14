DROP TABLE sessions;

-- The log is append-only, so anonymous lines stay: the narrower check applies to new lines only.
ALTER TABLE audit_log DROP CONSTRAINT audit_log_actor_kind_check,
    ADD CONSTRAINT audit_log_actor_kind_check CHECK (actor_kind IN ('user', 'token', 'agent')) NOT VALID;

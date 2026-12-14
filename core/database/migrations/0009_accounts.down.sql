DROP INDEX audit_log_actor_idx;
DELETE FROM permissions WHERE permission = 'audit.read';
-- Sessions without a token (passkeys) cannot be kept.
DELETE FROM sessions WHERE token_id IS NULL;
ALTER TABLE sessions DROP COLUMN passkey_id;
DROP TABLE recovery_codes;
DROP TABLE webauthn_ceremonies;
DROP TABLE passkeys;
DROP INDEX sessions_user_idx;
ALTER TABLE sessions
    ALTER COLUMN token_id SET NOT NULL,
    DROP COLUMN id,
    DROP COLUMN user_id,
    DROP COLUMN address,
    DROP COLUMN user_agent,
    DROP COLUMN reauthenticated_at;
DROP TABLE invitations;
ALTER TABLE users DROP COLUMN agent;

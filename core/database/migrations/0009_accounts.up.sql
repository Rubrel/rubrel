-- Administration of accounts (ADR 0052): invitations, sessions people can list and end, passkeys and
-- recovery codes, and the permission to read the audit log.

-- A person, or a site agent's account (ADR 0016), which never signs in.
ALTER TABLE users ADD COLUMN agent boolean NOT NULL DEFAULT false;
UPDATE users u SET agent = true
WHERE EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id AND r.for_agents)
  AND NOT EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id AND NOT r.for_agents);

-- One sign-in code per account, stored as its SHA-256, gone once used.
CREATE TABLE invitations (
    user_id    uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    hash       bytea NOT NULL UNIQUE CHECK (octet_length(hash) = 32),
    expires_at timestamptz NOT NULL
);

CREATE TABLE passkeys (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    credential_id bytea NOT NULL UNIQUE,
    name          text NOT NULL,
    -- The public key and counters, as the WebAuthn library keeps them. It holds no secret.
    credential    jsonb NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_used_at  timestamptz
);
CREATE INDEX passkeys_user_idx ON passkeys (user_id);

-- A session is listed and ended by its id, never by its secret. A passkey session has no token.
ALTER TABLE sessions
    ADD COLUMN id                 uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    ADD COLUMN user_id            uuid REFERENCES users (id) ON DELETE CASCADE,
    ADD COLUMN address            inet,
    ADD COLUMN user_agent         text NOT NULL DEFAULT '',
    ADD COLUMN reauthenticated_at timestamptz,
    -- Removing a passkey ends the sessions it opened.
    ADD COLUMN passkey_id         uuid REFERENCES passkeys (id) ON DELETE CASCADE;
UPDATE sessions s SET user_id = t.owner_id, reauthenticated_at = s.created_at FROM api_tokens t WHERE t.id = s.token_id;
ALTER TABLE sessions
    ALTER COLUMN user_id SET NOT NULL,
    ALTER COLUMN reauthenticated_at SET NOT NULL,
    ALTER COLUMN token_id DROP NOT NULL;
CREATE INDEX sessions_user_idx ON sessions (user_id);

-- A WebAuthn challenge in progress: used once, short-lived, keyed by the hash of a random handle.
CREATE TABLE webauthn_ceremonies (
    hash       bytea PRIMARY KEY CHECK (octet_length(hash) = 32),
    user_id    uuid REFERENCES users (id) ON DELETE CASCADE,
    purpose    text NOT NULL CHECK (purpose IN ('register', 'signin', 'reauth')),
    data       jsonb NOT NULL,
    expires_at timestamptz NOT NULL
);

CREATE TABLE recovery_codes (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    hash    bytea NOT NULL CHECK (octet_length(hash) = 32),
    PRIMARY KEY (user_id, hash)
);

INSERT INTO permissions (role_id, permission, scope)
SELECT r.id, 'audit.read', 'all' FROM roles r WHERE r.handle = 'site_admin'
ON CONFLICT DO NOTHING;

CREATE INDEX audit_log_actor_idx ON audit_log (actor_id, id DESC);

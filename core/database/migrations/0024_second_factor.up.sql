-- The second factor of a sign-in that is not a passkey (F-USR-02, ADR 0096).

-- One authenticator app (TOTP) per account. The secrets are sealed with a key derived from
-- RUBREL_SECRET_KEY and bound to their account. A new one stays pending until a code of it was typed, and
-- the one in use keeps working until then.
CREATE TABLE totp_factors (
    user_id       uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    secret        bytea,
    confirmed_at  timestamptz,
    -- The time step of the last code accepted: neither it nor an older one is accepted again.
    last_step     bigint NOT NULL DEFAULT 0,
    pending       bytea,
    pending_until timestamptz,
    CHECK ((secret IS NULL) = (confirmed_at IS NULL)),
    CHECK ((pending IS NULL) = (pending_until IS NULL))
);

-- A sign-in whose first factor was accepted and whose second is awaited: short-lived, a few tries, keyed by
-- the hash of a random handle.
CREATE TABLE sign_in_challenges (
    hash       bytea PRIMARY KEY CHECK (octet_length(hash) = 32),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_id   uuid NOT NULL REFERENCES api_tokens (id) ON DELETE CASCADE,
    attempts   integer NOT NULL DEFAULT 0,
    expires_at timestamptz NOT NULL
);

-- When the session gave a second factor. A passkey is one by itself, so its sessions leave it empty.
ALTER TABLE sessions ADD COLUMN second_factor_at timestamptz;

-- Whether the holders of a role need a second factor. Null follows the rule: roles that manage the schema,
-- the users, the settings or personal data do.
ALTER TABLE roles ADD COLUMN second_factor boolean;

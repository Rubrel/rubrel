-- Passwords (F-USR-02, ADR 0097): off unless the site turns them on (site_settings, key 'sign_in').

-- One per account, as an Argon2id hash with its parameters. A new password is a new row, so that what the
-- old one opened ends with it.
CREATE TABLE passwords (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Checked at commit: the new row is there before the old one goes, for the session that changes it.
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE UNIQUE DEFERRABLE INITIALLY DEFERRED,
    hash       text NOT NULL CHECK (hash LIKE '$argon2id$%'),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- A session is opened with a token, a password, or a passkey (neither).
ALTER TABLE sessions ADD COLUMN password_id uuid REFERENCES passwords (id) ON DELETE CASCADE;
CREATE INDEX sessions_password_idx ON sessions (password_id) WHERE password_id IS NOT NULL;

ALTER TABLE sign_in_challenges ALTER COLUMN token_id DROP NOT NULL;
ALTER TABLE sign_in_challenges ADD COLUMN password_id uuid REFERENCES passwords (id) ON DELETE CASCADE;
ALTER TABLE sign_in_challenges ADD CONSTRAINT sign_in_challenges_one_first_factor
    CHECK (num_nonnulls(token_id, password_id) = 1);

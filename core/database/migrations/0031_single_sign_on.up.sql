-- Single sign-on with OpenID Connect (F-USR-02, ADR 0097).

-- The account of a person at the provider: the pair (issuer, subject), never an email, says who it is.
CREATE TABLE identities (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    issuer       text NOT NULL,
    subject      text NOT NULL,
    -- As the provider said it last, to recognize the account in a list. Nothing is decided on it.
    email        text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    UNIQUE (issuer, subject),
    UNIQUE (user_id, issuer)
);

-- A request sent to the provider and not answered yet: short-lived, used once, keyed by the hash of what the
-- address and the browser hold.
CREATE TABLE sso_requests (
    hash       bytea PRIMARY KEY CHECK (octet_length(hash) = 32),
    -- Who links an account; none when signing in.
    user_id    uuid REFERENCES users (id) ON DELETE CASCADE,
    nonce      text NOT NULL,
    verifier   text NOT NULL,
    expires_at timestamptz NOT NULL
);

-- A session is opened with a token, a password, an account at the provider, or a passkey (none of them).
ALTER TABLE sessions ADD COLUMN identity_id uuid REFERENCES identities (id) ON DELETE CASCADE;
CREATE INDEX sessions_identity_idx ON sessions (identity_id) WHERE identity_id IS NOT NULL;

ALTER TABLE sign_in_challenges ADD COLUMN identity_id uuid REFERENCES identities (id) ON DELETE CASCADE;
ALTER TABLE sign_in_challenges DROP CONSTRAINT sign_in_challenges_one_first_factor;
ALTER TABLE sign_in_challenges ADD CONSTRAINT sign_in_challenges_one_first_factor
    CHECK (num_nonnulls(token_id, password_id, identity_id) = 1);

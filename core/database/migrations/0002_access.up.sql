-- Users, roles, API tokens and the audit log (docs/specs/Technical.md, "Data model"; ADR 0013).
-- Sign-in (passkeys, password, 2FA) and sessions come with their own migrations.

CREATE TABLE users (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email       text NOT NULL,
    name        text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    -- A disabled user keeps their history but neither signs in nor uses their tokens.
    disabled_at timestamptz
);

CREATE UNIQUE INDEX users_email_key ON users (lower(email));

CREATE TABLE roles (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    handle       text NOT NULL UNIQUE,
    name         text NOT NULL,
    -- Every permission, including on collections created later: the technical administrator only.
    unrestricted boolean NOT NULL DEFAULT false,
    -- A site agent role (ADR 0016): never publish, delete, users, settings, schema or extensions.
    for_agents   boolean NOT NULL DEFAULT false,
    -- Bumped by every change; compiled permission sets are cached per role version.
    version      integer NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CHECK (NOT (unrestricted AND for_agents))
);

-- The grants of a role: `<resource>[:<qualifier>].<action>` with its scope (ADR 0013).
CREATE TABLE permissions (
    role_id    bigint NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    permission text NOT NULL,
    scope      text NOT NULL CHECK (scope IN ('own', 'all')),
    PRIMARY KEY (role_id, permission)
);

-- Fields a role may not read (hidden) or not write (read_only); other fields follow the collection.
CREATE TABLE field_rules (
    role_id    bigint NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    collection text NOT NULL,
    field      text NOT NULL,
    access     text NOT NULL CHECK (access IN ('hidden', 'read_only')),
    PRIMARY KEY (role_id, collection, field)
);

CREATE TABLE user_roles (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id bigint NOT NULL REFERENCES roles (id) ON DELETE RESTRICT,
    PRIMARY KEY (user_id, role_id)
);

CREATE INDEX user_roles_role_idx ON user_roles (role_id);

-- Only the SHA-256 of a token is stored, with a short display prefix: never the token itself.
CREATE TABLE api_tokens (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind           text NOT NULL CHECK (kind IN ('pat', 'agt', 'pub')),
    owner_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name           text NOT NULL,
    display_prefix text NOT NULL,
    hash           bytea NOT NULL UNIQUE CHECK (octet_length(hash) = 32),
    -- Collections, actions and networks the token is limited to.
    restrictions   jsonb NOT NULL DEFAULT '{}',
    expires_at     timestamptz CHECK (kind = 'pub' OR expires_at IS NOT NULL),
    revoked_at     timestamptz,
    last_used_at   timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX api_tokens_owner_idx ON api_tokens (owner_id);

-- Addresses a token was used from: the first use from a new one is audited (ADR 0013).
CREATE TABLE api_token_addresses (
    token_id      uuid NOT NULL REFERENCES api_tokens (id) ON DELETE CASCADE,
    address       inet NOT NULL,
    first_seen_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (token_id, address)
);

-- Append-only: the trigger below refuses every update, delete and truncate. The actor is not a foreign
-- key, so that the log outlives users and tokens.
CREATE TABLE audit_log (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    actor_kind  text NOT NULL CHECK (actor_kind IN ('user', 'token', 'agent')),
    actor_id    text NOT NULL,
    action      text NOT NULL,
    target      text NOT NULL DEFAULT '',
    request_id  text NOT NULL DEFAULT '',
    address     inet,
    detail      jsonb NOT NULL DEFAULT '{}'
);

CREATE INDEX audit_log_occurred_idx ON audit_log (occurred_at DESC);

CREATE FUNCTION audit_log_is_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit_log is append-only';
END
$$;

CREATE TRIGGER audit_log_no_change BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION audit_log_is_append_only();
CREATE TRIGGER audit_log_no_truncate BEFORE TRUNCATE ON audit_log
    FOR EACH STATEMENT EXECUTE FUNCTION audit_log_is_append_only();

-- The five default roles (ADR 0013), editable. Entry permissions are per collection and there is no
-- wildcard but the technical administrator's, so the other roles receive collection grants when a
-- collection is created; here they only hold what does not depend on collections.
INSERT INTO roles (handle, name, unrestricted, for_agents) VALUES
    ('technical_admin', 'Technical administrator', true, false),
    ('site_admin', 'Site administrator', false, false),
    ('managing_editor', 'Managing editor', false, false),
    ('editor', 'Editor', false, false),
    ('ai_agent', 'AI agent', false, true);

INSERT INTO permissions (role_id, permission, scope)
SELECT r.id, g.permission, g.scope
FROM (VALUES
    ('site_admin', 'assets.read', 'all'), ('site_admin', 'assets.create', 'all'),
    ('site_admin', 'assets.update', 'all'), ('site_admin', 'assets.delete', 'all'),
    ('site_admin', 'users.read', 'all'), ('site_admin', 'users.manage', 'all'),
    ('site_admin', 'settings.read', 'all'), ('site_admin', 'settings.manage', 'all'),
    ('site_admin', 'agents.read', 'all'), ('site_admin', 'agents.manage', 'all'),
    ('managing_editor', 'assets.read', 'all'), ('managing_editor', 'assets.create', 'all'),
    ('managing_editor', 'assets.update', 'all'), ('managing_editor', 'assets.delete', 'all'),
    ('editor', 'assets.read', 'all'), ('editor', 'assets.create', 'all'), ('editor', 'assets.update', 'own'),
    ('ai_agent', 'assets.read', 'all')
) AS g (role, permission, scope)
JOIN roles r ON r.handle = g.role;

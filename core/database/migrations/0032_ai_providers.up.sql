-- AI providers, their keys and the consent to send them data (F-IA-01, F-IA-05, ADR 0098, ADR 0099).
-- A new site has no row here: nothing is sent to anyone until an administrator adds one and consents.

CREATE TABLE ai_providers (
    id         uuid PRIMARY KEY,
    name       text NOT NULL CHECK (name <> ''),
    kind       text NOT NULL CHECK (kind IN ('anthropic', 'openai')),
    base_url   text NOT NULL CHECK (base_url <> ''),
    -- The model a task uses unless its profile names another.
    model      text NOT NULL DEFAULT '',
    -- The API key, sealed with the server's key and bound to this row, kind and base URL: it opens for no
    -- other destination. It is never read out; the hint is its last four characters.
    api_key    bytea,
    key_hint   text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ai_providers_name_key ON ai_providers (lower(name));

-- What was agreed to, by whom and when: a line is ended, never removed, and outlives its provider.
CREATE TABLE ai_consents (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_id   uuid REFERENCES ai_providers (id) ON DELETE SET NULL,
    provider_name text NOT NULL,
    kind          text NOT NULL,
    base_url      text NOT NULL,
    -- What may be sent: the text of entries, the files of the media library.
    classes       text[] NOT NULL CHECK (cardinality(classes) > 0 AND classes <@ ARRAY['text', 'media']),
    -- A user's identifier, or the pseudonym that replaces it when the person is erased (ADR 0101).
    given_by      text NOT NULL,
    given_at      timestamptz NOT NULL DEFAULT now(),
    revoked_by    text NOT NULL DEFAULT '',
    revoked_at    timestamptz
);
CREATE UNIQUE INDEX ai_consents_current_key ON ai_consents (provider_id) WHERE revoked_at IS NULL;

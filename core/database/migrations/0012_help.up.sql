-- Contextual help (ADR 0079): what a site changed of the help the product ships, and who has seen a tour.

-- One row per key, locale and level that a site administrator wrote. The text the product ships is not
-- here: it is declared in code, so an upgrade improves it without touching what a site wrote.
CREATE TABLE help_entries (
    key        text NOT NULL CHECK (key <> ''),
    locale     text NOT NULL CHECK (locale <> ''),
    hint       text NOT NULL DEFAULT '',
    tooltip    text NOT NULL DEFAULT '',
    panel      text NOT NULL DEFAULT '',
    -- The steps of a tour: [{"target": "...", "title": "...", "body": "..."}].
    steps      jsonb NOT NULL DEFAULT '[]',
    -- Who wrote it last; the audit log keeps the history, so this is not a foreign key.
    updated_by text NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (key, locale)
);

-- The tours a person has finished or dismissed: a tour starts by itself once per person.
CREATE TABLE help_tours_seen (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    tour    text NOT NULL CHECK (tour <> ''),
    seen_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, tour)
);

-- The permission to override the help (ADR 0079, amending ADR 0013). The technical administrator is
-- unrestricted and already has it; the site administrator receives it here.
INSERT INTO permissions (role_id, permission, scope)
SELECT r.id, 'help.manage', 'all' FROM roles r WHERE r.handle = 'site_admin'
ON CONFLICT DO NOTHING;

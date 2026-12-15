-- Soft locks on entries (F-EDIT-05) and saved entry templates (F-EDIT-02), ADR 0080.
--
-- The lock lives in the database, not in the memory of one server, so that two instances agree on who is
-- editing an entry. Every comparison of time is made with the database's now(): the instances' clocks
-- never decide whether a lock has expired.

-- One row per entry: who holds the lock, from which window (tab), and when it last said it was alive.
-- Nothing reads an expired row as a lock; the next claim replaces it.
CREATE TABLE entry_locks (
    entry_id     uuid PRIMARY KEY REFERENCES entries (id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- A random name the editor makes for each window: two windows of one person warn each other.
    tab          text NOT NULL CHECK (tab <> ''),
    holder_name  text NOT NULL DEFAULT '',
    acquired_at  timestamptz NOT NULL DEFAULT now(),
    heartbeat_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX entry_locks_heartbeat_idx ON entry_locks (heartbeat_at);

-- A template is the data of an entry kept to start others from: its fields, and its block document with
-- the blocks that are locked.
CREATE TABLE entry_templates (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    collection_id bigint NOT NULL REFERENCES schema_definitions (id) ON DELETE CASCADE,
    name          text NOT NULL CHECK (name <> ''),
    description   text NOT NULL DEFAULT '',
    data          jsonb NOT NULL,
    created_by    uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX entry_templates_name_key ON entry_templates (collection_id, lower(name));

-- The permission to save and delete templates and to change the blocks they lock (ADR 0080, amending
-- ADR 0013). The technical administrator is unrestricted and already has it.
INSERT INTO permissions (role_id, permission, scope)
SELECT r.id, 'templates.manage', 'all' FROM roles r WHERE r.handle = 'site_admin'
ON CONFLICT DO NOTHING;

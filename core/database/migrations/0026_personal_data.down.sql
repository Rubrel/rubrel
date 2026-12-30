-- The previous version does not know the permission, and refuses a role that grants it.
DELETE FROM permissions WHERE permission = 'privacy.manage';

CREATE OR REPLACE FUNCTION audit_log_is_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit_log is append-only';
END
$$;

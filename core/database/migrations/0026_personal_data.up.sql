-- Export and erasure of a person's data, and retention of the audit log (ADR 0101).

-- The log stays append-only for everything but two functions of the store, which announce themselves for
-- the length of their transaction. It is a guard against a mistake in our own code, as the trigger always
-- was: whoever can run SQL as the owner of the table can drop it.
--
--   erase  replaces who a line is about (the actor, the target, the detail, the address) with a pseudonym;
--          what happened, when, in which request and by what kind of actor never changes.
--   purge  forgets lines past the retention, and never one of the last 30 days, whatever is asked.
CREATE OR REPLACE FUNCTION audit_log_is_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    allowed text := coalesce(current_setting('rubrel.audit_log', true), '');
BEGIN
    IF TG_OP = 'UPDATE' AND allowed = 'erase' THEN
        IF (NEW.id, NEW.occurred_at, NEW.actor_kind, NEW.action, NEW.request_id)
            IS NOT DISTINCT FROM (OLD.id, OLD.occurred_at, OLD.actor_kind, OLD.action, OLD.request_id) THEN
            RETURN NEW;
        END IF;
    ELSIF TG_OP = 'DELETE' AND allowed = 'purge' THEN
        IF OLD.occurred_at < now() - interval '30 days' THEN
            RETURN OLD;
        END IF;
    END IF;
    RAISE EXCEPTION 'audit_log is append-only';
END
$$;

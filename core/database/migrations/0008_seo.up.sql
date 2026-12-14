-- The public site (F-SEO-01, F-SEO-02; ADR 0051): redirects and site settings.

-- Redirects written by a person. Both ends are local paths, so a redirect can never leave the site:
-- the service checks it, and these constraints hold it whatever writes the table.
CREATE TABLE redirects (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    from_path   text NOT NULL UNIQUE,
    to_path     text NOT NULL,
    status      integer NOT NULL CHECK (status IN (301, 302)),
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT redirects_local CHECK (
        from_path LIKE '/%' AND to_path LIKE '/%'
        AND from_path NOT LIKE '//%' AND to_path NOT LIKE '//%'
        AND strpos(from_path, chr(92)) = 0 AND strpos(to_path, chr(92)) = 0
        AND from_path !~ '[[:cntrl:][:space:]]' AND to_path !~ '[[:cntrl:][:space:]]'
        AND from_path <> to_path)
);

CREATE INDEX redirects_to_idx ON redirects (to_path);

-- Where published entries used to be. A row names an entry, not a target: the target is computed when
-- asked, from where the entry is online then, so renaming twice never chains nor loops.
CREATE TABLE slug_history (
    id            bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
    collection_id bigint NOT NULL REFERENCES schema_definitions (id) ON DELETE CASCADE,
    locale        text NOT NULL,
    slug          text NOT NULL,
    entry_id      uuid NOT NULL REFERENCES entries (id) ON DELETE CASCADE,
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (collection_id, locale, slug)
);

CREATE INDEX slug_history_entry_idx ON slug_history (entry_id);

-- A trigger rather than code: every path that moves a published copy (publish, scheduled publish,
-- unpublish then publish under another slug) records it, in the same transaction.
CREATE FUNCTION remember_published_slug() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.published_slug IS NOT NULL
        AND (OLD.published_slug, OLD.published_locale) IS DISTINCT FROM (NEW.published_slug, NEW.published_locale) THEN
        INSERT INTO slug_history (collection_id, locale, slug, entry_id)
        VALUES (OLD.collection_id, OLD.published_locale, OLD.published_slug, OLD.id)
        ON CONFLICT (collection_id, locale, slug) DO UPDATE SET entry_id = excluded.entry_id, created_at = now();
    END IF;
    -- A page that is online takes its address back.
    IF NEW.published_slug IS NOT NULL THEN
        DELETE FROM slug_history
        WHERE collection_id = NEW.collection_id AND locale = NEW.published_locale AND slug = NEW.published_slug;
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER entries_remember_published_slug AFTER UPDATE OF published_slug, published_locale ON entries
    FOR EACH ROW EXECUTE FUNCTION remember_published_slug();

CREATE TABLE site_settings (
    key        text PRIMARY KEY,
    value      jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- The sitemap and llms.txt read every published entry of a collection in this order.
CREATE INDEX entries_published_at_idx ON entries (collection_id, published_at DESC, id)
    WHERE published_revision IS NOT NULL AND deleted_at IS NULL;

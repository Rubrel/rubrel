-- Site search (F-RECH-02; ADR 0076): full text over the published copy of entries, kept in step by a
-- trigger so that no write path (publish, scheduled publish, unpublish, delete, schema migration, SQL)
-- can leave the index behind. The index is a list of candidates: every query also checks the entry
-- itself, so a stale row can never show something that is offline.
--
-- The extensions are trusted ones (PostgreSQL 13 and later): the owner of the database may create
-- them. They are not dropped when this migration is reverted, since other objects of the database may use them.
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS unaccent;

-- One text search configuration per language PostgreSQL has a stemmer for, that also folds accents
-- (the unaccent dictionary comes first), so that "ete" finds "été" while a snippet keeps the page's
-- own spelling. Other languages get the same without a stemmer.
DO $$
DECLARE
    language record;
BEGIN
    FOR language IN SELECT * FROM (VALUES
        ('en', 'english'), ('fr', 'french'), ('de', 'german'), ('es', 'spanish'),
        ('it', 'italian'), ('pt', 'portuguese'), ('nl', 'dutch'), ('simple', 'simple')
    ) AS v (code, name) LOOP
        EXECUTE format('CREATE TEXT SEARCH CONFIGURATION search_%s (COPY = pg_catalog.%I)', language.code, language.name);
        EXECUTE format('ALTER TEXT SEARCH CONFIGURATION search_%s ALTER MAPPING FOR asciihword, hword_asciipart, word, hword, hword_part WITH unaccent, %s',
            language.code, CASE WHEN language.code = 'simple' THEN 'simple' ELSE language.name || '_stem' END);
    END LOOP;
END
$$;

-- The configuration of a locale.
CREATE FUNCTION search_config(locale text) RETURNS regconfig LANGUAGE sql STABLE PARALLEL SAFE AS $$
    SELECT CASE lower(split_part(locale, '-', 1))
        WHEN 'en' THEN 'search_en'::regconfig
        WHEN 'fr' THEN 'search_fr'::regconfig
        WHEN 'de' THEN 'search_de'::regconfig
        WHEN 'es' THEN 'search_es'::regconfig
        WHEN 'it' THEN 'search_it'::regconfig
        WHEN 'pt' THEN 'search_pt'::regconfig
        WHEN 'nl' THEN 'search_nl'::regconfig
        ELSE 'search_simple'::regconfig
    END
$$;

-- The words a visitor reads in a JSON value: every string except the identifiers, addresses, dates and
-- the values of keys that are not text (a block's type, a link's href, a media id, a class).
CREATE FUNCTION search_text(value jsonb, depth integer DEFAULT 0) RETURNS text LANGUAGE plpgsql IMMUTABLE PARALLEL SAFE AS $$
DECLARE
    found text := '';
    item record;
    part text;
BEGIN
    IF depth > 32 THEN
        RETURN '';
    END IF;
    CASE jsonb_typeof(value)
        WHEN 'string' THEN
            part := value #>> '{}';
            IF part ~ '^(https?://|mailto:|tel:|/|#)\S*$'
                OR part ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
                OR part ~ '^#[0-9a-fA-F]{6}$'
                OR part ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}([T ].*)?$' THEN
                RETURN '';
            END IF;
            RETURN part;
        WHEN 'array' THEN
            FOR item IN SELECT e.value FROM jsonb_array_elements(value) AS e LOOP
                found := found || ' ' || search_text(item.value, depth + 1);
            END LOOP;
        WHEN 'object' THEN
            FOR item IN SELECT e.key, e.value FROM jsonb_each(value) AS e LOOP
                IF item.key !~ '^(type|id|class|className|classes|style|styles|anchor|media|marks|variant|align|rel|target|mime|mimeType|format|lang|filename|fileName)$'
                    AND item.key !~ '(Url|URL|Href|Src|Uri|Id|_url|_href|_src|_id)$' THEN
                    found := found || ' ' || search_text(item.value, depth + 1);
                END IF;
            END LOOP;
        ELSE
            RETURN '';
    END CASE;
    RETURN btrim(found);
END
$$;

-- tsvector has no aggregate of its own.
CREATE AGGREGATE search_vector_agg(tsvector) (SFUNC = tsvector_concat, STYPE = tsvector, INITCOND = '');

-- One row per published entry that a visitor may find: the combined vector the index is read through,
-- and the short text typos are corrected against.
CREATE TABLE search_documents (
    entry_id      uuid PRIMARY KEY REFERENCES entries (id) ON DELETE CASCADE,
    collection_id bigint NOT NULL,
    locale        text NOT NULL,
    revision      integer NOT NULL,
    vector        tsvector NOT NULL,
    -- Titles and short fields, lower case and without accents, for the trigram index.
    fuzzy         text NOT NULL
);

-- One row per top-level field: a caller who may not read a field is searched without its row, and a
-- snippet is cut from the rows the caller may read only (ADR 0013).
CREATE TABLE search_fields (
    entry_id uuid NOT NULL REFERENCES search_documents (entry_id) ON DELETE CASCADE,
    field    text NOT NULL,
    weight   text NOT NULL,
    text     text NOT NULL,
    vector   tsvector NOT NULL,
    PRIMARY KEY (entry_id, field)
);

CREATE INDEX search_documents_vector_idx ON search_documents USING gin (vector);
CREATE INDEX search_documents_fuzzy_idx ON search_documents USING gin (fuzzy gin_trgm_ops);
CREATE INDEX search_documents_collection_idx ON search_documents (collection_id, locale);

-- Rewrites the rows of an entry from its published copy; an entry that is offline, deleted or that asked
-- not to be indexed (seo.noindex) has none.
CREATE FUNCTION search_sync() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    config regconfig;
BEGIN
    DELETE FROM search_documents WHERE entry_id = NEW.id;
    IF NEW.published_revision IS NULL OR NEW.deleted_at IS NOT NULL
        OR (NEW.published_data #>> '{seo,noindex}') = 'true' THEN
        RETURN NULL;
    END IF;
    config := search_config(NEW.published_locale);
    -- One statement: the foreign key of the fields is checked once the document row exists.
    WITH fields AS (
        SELECT f.field, f.weight, f.text, setweight(to_tsvector(config, f.text), f.weight::"char") AS vector
        FROM (
            SELECT e.key AS field,
                   left(search_text(e.value), 200000) AS text,
                   CASE WHEN e.key = 'title' THEN 'A'
                        WHEN e.key = 'seo' THEN 'B'
                        WHEN jsonb_typeof(e.value) = 'string' AND length(e.value #>> '{}') <= 400 THEN 'B'
                        ELSE 'D' END AS weight
            FROM jsonb_each(NEW.published_data) AS e
        ) f
        WHERE f.text <> ''
    ), document AS (
        INSERT INTO search_documents (entry_id, collection_id, locale, revision, vector, fuzzy)
        SELECT NEW.id, NEW.collection_id, NEW.published_locale, NEW.published_revision,
               coalesce(search_vector_agg(vector), ''),
               left(lower(unaccent(coalesce(string_agg(text, ' ') FILTER (WHERE weight IN ('A', 'B')), ''))), 1000)
        FROM fields
    )
    INSERT INTO search_fields (entry_id, field, weight, text, vector)
    SELECT NEW.id, field, weight, text, vector FROM fields;
    RETURN NULL;
END
$$;

CREATE TRIGGER entries_search_insert AFTER INSERT ON entries
    FOR EACH ROW WHEN (NEW.published_revision IS NOT NULL) EXECUTE FUNCTION search_sync();
CREATE TRIGGER entries_search_update
    AFTER UPDATE OF published_revision, published_data, published_locale, collection_id, deleted_at ON entries
    FOR EACH ROW EXECUTE FUNCTION search_sync();

-- Entries that are online before this migration: naming a column of the trigger in SET runs it.
UPDATE entries SET published_revision = published_revision
WHERE published_revision IS NOT NULL AND deleted_at IS NULL;

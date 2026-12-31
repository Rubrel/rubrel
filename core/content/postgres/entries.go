package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
)

// entryColumns are read by scanEntry, in this order, with whether the entry is out of date after them.
const entryColumns = `SELECT e.id::text, d.handle, e.schema_version, e.slug, e.locale, e.status, e.data,
		e.created_at, e.updated_at, e.author_id, e.revision, coalesce(e.published_revision, 0), e.published_at,
		coalesce(e.scheduled_revision, 0), e.publish_at, e.unpublish_at,
		coalesce(e.scheduled_by_kind, ''), coalesce(e.scheduled_by_id, ''),
		coalesce(e.published_slug, ''), coalesce(e.published_locale, ''), e.sort_position,
		coalesce(e.translation_group::text, '')`

// outdated tells whether the text of an entry's source was written after its own (ADR 0103): the source
// is the entry the group is named after.
const outdated = `EXISTS (SELECT 1 FROM entries s WHERE s.id = e.translation_group AND s.id <> e.id AND s.deleted_at IS NULL
		AND coalesce(s.text_changed_at, s.created_at) > coalesce(e.text_changed_at, e.created_at))`

// entriesFrom and publishedFrom are the relation a listing reads, without its WHERE: a tree order joins
// its own rows between the two.
const entriesFrom = entryColumns + `, ` + outdated + `
	FROM entries e JOIN schema_definitions d ON d.id = e.collection_id`

// publishedFrom shows the published copy of each entry that is online under the names of the working
// copy's columns, so that one query grammar reads both. Nothing of the working copy passes through,
// nor any editorial plan, nor that its translation is behind, and an entry past its unpublish time is hidden even before the scheduler gets to it.
const publishedFrom = entryColumns + `, false
	FROM (SELECT id, collection_id, published_schema_version AS schema_version, published_slug AS slug,
			published_locale AS locale, 'published'::text AS status, published_data AS data, created_at,
			published_at AS updated_at, author_id, published_revision AS revision, published_revision,
			published_at, NULL::integer AS scheduled_revision, NULL::timestamptz AS publish_at,
			NULL::timestamptz AS unpublish_at, NULL::text AS scheduled_by_kind, NULL::text AS scheduled_by_id,
			published_slug, published_locale, deleted_at, sort_position, translation_group
		FROM entries
		WHERE published_revision IS NOT NULL AND (unpublish_at IS NULL OR unpublish_at > now())) e
	JOIN schema_definitions d ON d.id = e.collection_id`

const (
	selectEntries   = entriesFrom + ` WHERE e.deleted_at IS NULL`
	selectPublished = publishedFrom + ` WHERE e.deleted_at IS NULL`
)

const (
	selectEntriesByID   = selectEntries + ` AND e.id = ANY($1::uuid[])`
	selectPublishedByID = selectPublished + ` AND e.id = ANY($1::uuid[])`
)

const (
	selectEntry          = selectEntries + ` AND e.id = $1`
	selectPublishedEntry = selectPublished + ` AND e.id = $1`
	lockEntry            = selectEntry + ` FOR UPDATE OF e`
)

func scanEntry(row pgx.CollectableRow) (content.Entry, error) {
	var e content.Entry
	p := &e.Publication
	err := row.Scan(&e.ID, &e.Collection, &e.SchemaVersion, &e.Slug, &e.Locale, &e.Status, &e.Data,
		&e.CreatedAt, &e.UpdatedAt, &e.AuthorID, &e.Revision, &p.PublishedRevision, &p.PublishedAt,
		&p.ScheduledRevision, &p.PublishAt, &p.UnpublishAt, &p.ScheduledBy.Kind, &p.ScheduledBy.ID,
		&p.PublishedSlug, &p.PublishedLocale, &e.Position, &e.Group, &e.Outdated)
	return e, err
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func readEntry(ctx context.Context, q querier, sql, id string) (content.Entry, error) {
	rows, _ := q.Query(ctx, sql, id)
	e, err := pgx.CollectExactlyOneRow(rows, scanEntry)
	return e, translate(err)
}

// Entry implements content.Repository.
func (r *Repository) Entry(ctx context.Context, id string) (content.Entry, error) {
	return readEntry(ctx, r.db, selectEntry, id)
}

// PublishedEntry implements content.Repository.
func (r *Repository) PublishedEntry(ctx context.Context, id string) (content.Entry, error) {
	return readEntry(ctx, r.db, selectPublishedEntry, id)
}

// FindEntries implements content.Repository.
func (r *Repository) FindEntries(ctx context.Context, q content.EntryQuery) ([]content.Entry, error) {
	sql, args := findEntries(q)
	rows, _ := r.db.Query(ctx, sql, args...)
	all, err := pgx.CollectRows(rows, scanEntry)
	return all, translate(err)
}

// CreateEntry implements content.Repository.
func (r *Repository) CreateEntry(ctx context.Context, e content.Entry, ev audit.Event) (content.Entry, error) {
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var id string
		if e.Group != "" {
			// The entry the group is named after joins it with its first translation.
			if _, err := tx.Exec(ctx, `UPDATE entries SET translation_group = id WHERE id = $1 AND translation_group IS NULL`, e.Group); err != nil {
				return err
			}
		}
		err := tx.QueryRow(ctx, `INSERT INTO entries (collection_id, schema_version, slug, locale, data, author_id, translation_group)
			SELECT id, current_version, $3, $4, $5, $6, nullif($7, '')::uuid FROM schema_definitions
			WHERE kind = 'collection' AND handle = $1 AND current_version = $2
			FOR SHARE
			RETURNING id::text`,
			e.Collection, e.SchemaVersion, e.Slug, e.Locale, e.Data, e.AuthorID, e.Group).Scan(&id)
		if err != nil {
			return err
		}
		ev.Target += id // the event of a creation names the collection: the ID exists only now
		return saved(ctx, tx, id, content.RevisionCreate, ev, &e)
	})
	if errors.Is(err, content.ErrNotFound) {
		return e, r.staleOrMissing(ctx, e.Collection)
	}
	return e, err
}

// UpdateEntry implements content.Repository.
func (r *Repository) UpdateEntry(ctx context.Context, e content.Entry, reason string, expect content.Expect, ev audit.Event, translations ...content.Rewrite) (content.Entry, error) {
	id := e.ID
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		// The schema cannot change under the write (ApplySchema locks it for update).
		if _, err := tx.Exec(ctx, `SELECT 1 FROM schema_definitions d JOIN entries e ON e.collection_id = d.id
			WHERE e.id = $1 FOR SHARE OF d`, e.ID); err != nil {
			return err
		}
		if err := lockEntries(ctx, tx, e, translations); err != nil {
			return err
		}
		if err := writeWorkingCopy(ctx, tx, e, expect); err != nil {
			return err
		}
		if err := saved(ctx, tx, id, reason, ev, &e); err != nil {
			return err
		}
		return writeTranslations(ctx, tx, translations)
	})
	if errors.Is(err, content.ErrNotFound) {
		if _, err := r.Entry(ctx, id); err != nil {
			return e, err
		}
		return e, content.ErrConflict
	}
	return e, err
}

// lockEntries locks an entry and the translations written with it: concurrent writers then number
// their revisions one after the other, each in a statement that sees the previous one. In the order
// of the IDs, so that two writers of one translation group never wait for each other.
func lockEntries(ctx context.Context, tx pgx.Tx, e content.Entry, translations []content.Rewrite) error {
	ids := []string{e.ID}
	for _, t := range translations {
		ids = append(ids, t.Entry.ID)
	}
	_, err := tx.Exec(ctx, `SELECT 1 FROM entries WHERE id = ANY($1::uuid[]) ORDER BY id FOR UPDATE`, ids)
	return err
}

func writeTranslations(ctx context.Context, tx pgx.Tx, translations []content.Rewrite) error {
	for _, t := range translations {
		if err := writeWorkingCopy(ctx, tx, t.Entry, content.Expect{Revision: t.Entry.Revision}); err != nil {
			return err
		}
		var written content.Entry
		if err := saved(ctx, tx, t.Entry.ID, content.RevisionUpdate, t.Event, &written); err != nil {
			return err
		}
	}
	return nil
}

// writeWorkingCopy writes an entry as expected, or nothing: pgx.ErrNoRows.
func writeWorkingCopy(ctx context.Context, tx pgx.Tx, e content.Entry, expect content.Expect) error {
	tag, err := tx.Exec(ctx, `UPDATE entries e
		SET slug = $3, locale = $4, data = $5, schema_version = d.current_version, updated_at = now(),
			text_changed_at = CASE WHEN $8 THEN now() ELSE e.text_changed_at END,
			revision = (SELECT max(number) + 1 FROM entry_revisions WHERE entry_id = e.id)
		FROM schema_definitions d
		WHERE e.id = $1 AND e.deleted_at IS NULL AND d.id = e.collection_id AND d.current_version = $2
			AND ($6 = '' OR e.status = $6) AND ($7 = 0 OR e.revision = $7)`,
		e.ID, e.SchemaVersion, e.Slug, e.Locale, e.Data, expect.Status, clampInt4(expect.Revision), e.TextChanged)
	if err == nil && tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

// saved records the revision and the audit line of a write, and reads the entry back into e.
func saved(ctx context.Context, tx pgx.Tx, id, reason string, ev audit.Event, e *content.Entry) error {
	author := ev.Actor
	if e.Suggestion != "" {
		author = audit.Actor{Kind: audit.AI, ID: e.Suggestion}
	}
	_, err := tx.Exec(ctx, `INSERT INTO entry_revisions
			(entry_id, number, schema_version, slug, locale, data, reason, author_kind, author_id)
		SELECT id, revision, schema_version, slug, locale, data, $2, $3, $4 FROM entries WHERE id = $1`,
		id, reason, author.Kind, author.ID)
	if err != nil {
		return err
	}
	if err := record(ctx, tx, ev); err != nil {
		return err
	}
	*e, err = readEntry(ctx, tx, selectEntry, id)
	return err
}

// inTx runs f in a transaction and translates what fails.
func (r *Repository) inTx(ctx context.Context, f func(pgx.Tx) error) error {
	return translate(pgx.BeginFunc(ctx, r.db, f))
}

// ChangeEntry implements content.Repository.
func (r *Repository) ChangeEntry(ctx context.Context, id string, change func(content.Entry) (content.Entry, audit.Event, error)) (content.Entry, error) {
	var after content.Entry
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		before, err := readEntry(ctx, tx, lockEntry, id)
		if err != nil {
			return err
		}
		next, ev, err := change(before)
		if err != nil {
			return err
		}
		if err := writePublication(ctx, tx, before, next); err != nil {
			return err
		}
		if err := record(ctx, tx, ev); err != nil {
			return err
		}
		after, err = readEntry(ctx, tx, selectEntry, id)
		return err
	})
	return after, err
}

func writePublication(ctx context.Context, tx pgx.Tx, before, next content.Entry) error {
	p := next.Publication
	_, err := tx.Exec(ctx, `UPDATE entries SET status = $2, scheduled_revision = nullif($3, 0), publish_at = $4,
			unpublish_at = $5, scheduled_by_kind = nullif($6, ''), scheduled_by_id = nullif($7, '')
		WHERE id = $1`,
		next.ID, next.Status, p.ScheduledRevision, p.PublishAt, p.UnpublishAt, p.ScheduledBy.Kind, p.ScheduledBy.ID)
	if err != nil {
		return err
	}
	switch {
	case p.PublishedRevision == 0:
		_, err = tx.Exec(ctx, `UPDATE entries SET published_revision = NULL, published_schema_version = NULL,
				published_slug = NULL, published_locale = NULL, published_data = NULL, published_at = NULL
			WHERE id = $1`, next.ID)
	case p.PublishedRevision != before.Publication.PublishedRevision || !sameTime(p.PublishedAt, before.Publication.PublishedAt):
		_, err = tx.Exec(ctx, `UPDATE entries e SET published_revision = r.number, published_schema_version = r.schema_version,
				published_slug = r.slug, published_locale = r.locale, published_data = r.data, published_at = $3
			FROM entry_revisions r WHERE e.id = $1 AND r.entry_id = e.id AND r.number = $2`,
			next.ID, p.PublishedRevision, p.PublishedAt)
	}
	return err
}

func sameTime(a, b *time.Time) bool { return a == b || (a != nil && b != nil && a.Equal(*b)) }

// DueEntries implements content.Repository.
func (r *Repository) DueEntries(ctx context.Context, now time.Time) ([]string, error) {
	rows, _ := r.db.Query(ctx, `SELECT id::text FROM entries
		WHERE deleted_at IS NULL AND (publish_at <= $1 OR unpublish_at <= $1) ORDER BY id`, now)
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return ids, translate(err)
}

// DeleteEntry implements content.Repository. The planned publication of a deleted entry goes with it.
func (r *Repository) DeleteEntry(ctx context.Context, id string, ev audit.Event) error {
	return r.removeAudited(ctx, ev, `UPDATE entries SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
}

// removeAudited runs a removal with its audit line; a removal of nothing is ErrNotFound.
func (r *Repository) removeAudited(ctx context.Context, ev audit.Event, sql string, args ...any) error {
	return translate(r.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, sql, args...)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return record(ctx, tx, ev)
	}))
}

// record appends an audit line in the transaction of the change it describes (ADR 0013).
func record(ctx context.Context, tx pgx.Tx, e audit.Event) error {
	detail := e.Detail
	if detail == nil {
		detail = []byte("{}")
	}
	_, err := tx.Exec(ctx, `INSERT INTO audit_log (actor_kind, actor_id, action, target, request_id, detail)
		VALUES ($1, $2, $3, $4, $5, $6)`, e.Actor.Kind, e.Actor.ID, e.Action, e.Target, e.RequestID, detail)
	return err
}

// EntriesByID implements content.Repository. The service sends UUIDs only.
func (r *Repository) EntriesByID(ctx context.Context, ids []string, published bool) ([]content.Entry, error) {
	query := selectEntriesByID
	if published {
		query = selectPublishedByID
	}
	rows, _ := r.db.Query(ctx, query, ids)
	all, err := pgx.CollectRows(rows, scanEntry)
	return all, translate(err)
}

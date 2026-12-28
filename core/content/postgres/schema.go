package postgres

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/content"
)

// schemaLock serializes schema changes, which read several definitions before writing them. The value
// is arbitrary but must stay stable.
const schemaLock = 7_301_964_200

// LockSchemas implements content.Repository with a session advisory lock on a connection of its own.
func (r *Repository) LockSchemas(ctx context.Context) (func(), error) {
	conn, err := r.db.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, schemaLock); err != nil {
		conn.Release()
		return nil, err
	}
	return func() {
		// Unlock even when the request was cancelled; a connection that cannot is closed, which
		// releases the lock too.
		if _, err := conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, schemaLock); err != nil {
			_ = conn.Conn().Close(context.WithoutCancel(ctx))
		}
		conn.Release()
	}, nil
}

// rewrite is one stored copy that a migration replaces.
type rewrite struct {
	copy content.StoredCopy
	data json.RawMessage
}

// pending is a change reviewed and not yet written.
type pending struct {
	change     content.SchemaChange
	definition int64
	rewrites   []rewrite
}

// ApplySchema implements content.Repository: every definition is locked, so no entry is written
// while its stored copies are reviewed, then everything is stored or nothing.
func (r *Repository) ApplySchema(ctx context.Context, changes []content.SchemaChange, decide func() error) ([]content.SchemaRevision, error) {
	var out []content.SchemaRevision
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		all := make([]pending, len(changes))
		for i, c := range changes {
			p, err := review(ctx, tx, c)
			if err != nil {
				return err
			}
			all[i] = p
		}
		if err := decide(); err != nil {
			return err
		}
		for _, p := range all {
			revision, err := p.write(ctx, tx)
			if err != nil {
				return err
			}
			out = append(out, revision)
		}
		return nil
	})
	return out, err
}

func review(ctx context.Context, tx pgx.Tx, c content.SchemaChange) (pending, error) {
	p := pending{change: c}
	if c.BasedOn == 0 {
		return p, p.create(ctx, tx)
	}
	var current int
	err := tx.QueryRow(ctx, `SELECT id, current_version FROM schema_definitions
		WHERE kind = $1 AND handle = $2 FOR UPDATE`, c.Kind, c.Handle).Scan(&p.definition, &current)
	if err != nil {
		return p, err
	}
	if current != c.BasedOn {
		return p, content.ErrConflict
	}
	if c.Review == nil {
		return p, nil
	}
	copies, err := storedCopies(ctx, tx, p.definition)
	for _, copy := range copies {
		if data := c.Review(copy); data != nil {
			p.rewrites = append(p.rewrites, rewrite{copy, data})
		}
	}
	return p, err
}

// storedCopies reads and locks every copy of a collection's entries: the working one, the published
// one and the revision waiting for its schedule when it is another one.
func storedCopies(ctx context.Context, tx pgx.Tx, definition int64) ([]content.StoredCopy, error) {
	rows, _ := tx.Query(ctx, `SELECT e.id::text, e.slug, e.deleted_at IS NOT NULL, e.data, e.published_data, s.data
		FROM entries e LEFT JOIN entry_revisions s
			ON s.entry_id = e.id AND s.number = e.scheduled_revision AND s.number <> e.revision
		WHERE e.collection_id = $1 ORDER BY e.id FOR UPDATE OF e`, definition)
	var out []content.StoredCopy
	var id, slug string
	var trashed bool
	var working, published, scheduled json.RawMessage
	_, err := pgx.ForEachRow(rows, []any{&id, &slug, &trashed, &working, &published, &scheduled}, func() error {
		for _, c := range []struct {
			kind string
			data json.RawMessage
		}{{content.WorkingCopy, working}, {content.PublishedCopy, published}, {content.ScheduledCopy, scheduled}} {
			if c.data != nil {
				// The driver reuses the scanned bytes.
				out = append(out, content.StoredCopy{EntryID: id, Slug: slug, Copy: c.kind, Trashed: trashed, Data: append(json.RawMessage(nil), c.data...)})
			}
		}
		return nil
	})
	return out, err
}

// create adds the definition, which the transaction forgets if the changes are not decided.
func (p *pending) create(ctx context.Context, tx pgx.Tx) error {
	c := p.change
	err := tx.QueryRow(ctx, `INSERT INTO schema_definitions (kind, handle, name, current_version)
		VALUES ($1, $2, $3, 1) RETURNING id`, c.Kind, c.Handle, c.Name).Scan(&p.definition)
	if err != nil {
		return err
	}
	return give(ctx, tx, c.Grants)
}

func (p pending) write(ctx context.Context, tx pgx.Tx) (content.SchemaRevision, error) {
	c := p.change
	if c.Settings != nil {
		if _, err := tx.Exec(ctx, `UPDATE schema_definitions SET name = $2, settings = $3, updated_at = now() WHERE id = $1`,
			p.definition, c.Settings.Name, settingsOf(*c.Settings)); err != nil {
			return content.SchemaRevision{}, err
		}
	}
	if c.Schema == nil {
		return content.SchemaRevision{}, record(ctx, tx, c.Event)
	}
	return p.publish(ctx, tx)
}

// publish stores the next version of the definition, its first one if the change creates it.
func (p pending) publish(ctx context.Context, tx pgx.Tx) (content.SchemaRevision, error) {
	c := p.change
	revision := content.SchemaRevision{Collection: c.Handle, Schema: c.Schema, AuthorKind: string(c.Event.Actor.Kind), AuthorID: c.Event.Actor.ID}
	err := tx.QueryRow(ctx, `WITH bumped AS (
			UPDATE schema_definitions SET current_version = $6::int + 1, updated_at = now(),
				name = coalesce(nullif($2, ''), name)
			WHERE id = $1 RETURNING id, current_version)
		INSERT INTO schema_revisions (definition_id, version, schema, author_kind, author_id)
		SELECT id, current_version, $3, $4, $5 FROM bumped
		RETURNING version, created_at`, p.definition, c.Name, c.Schema, revision.AuthorKind, revision.AuthorID, c.BasedOn).Scan(&revision.Version, &revision.CreatedAt)
	if err != nil {
		return revision, err
	}
	batch := &pgx.Batch{}
	for _, w := range p.rewrites {
		p.rewrite(batch, w, revision.Version)
	}
	for _, rename := range c.Renames {
		followRename(batch, c.Handle, rename)
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return revision, err
	}
	return revision, record(ctx, tx, c.Event)
}

func (p pending) rewrite(batch *pgx.Batch, w rewrite, version int) {
	if w.copy.Copy == content.PublishedCopy {
		batch.Queue(`UPDATE entries SET published_data = $2, published_schema_version = $3 WHERE id = $1`,
			w.copy.EntryID, w.data, version)
		return
	}
	batch.Queue(`UPDATE entries e SET data = $2, schema_version = $3, updated_at = now(),
			revision = (SELECT max(number) + 1 FROM entry_revisions WHERE entry_id = e.id)
		WHERE id = $1`, w.copy.EntryID, w.data, version)
	batch.Queue(`INSERT INTO entry_revisions
			(entry_id, number, schema_version, slug, locale, data, reason, author_kind, author_id)
		SELECT id, revision, schema_version, slug, locale, data, 'migration', $2, $3 FROM entries WHERE id = $1`,
		w.copy.EntryID, p.change.Event.Actor.Kind, p.change.Event.Actor.ID)
}

// followRename copies the field rules of a renamed field to its new key, the stricter one winning.
// The old key keeps its rules: the entries' history still holds it (ADR 0013).
func followRename(batch *pgx.Batch, collection string, rename content.Rename) {
	batch.Queue(`WITH copied AS (
			INSERT INTO field_rules (role_id, collection, field, access)
			SELECT role_id, collection, $3, access FROM field_rules WHERE collection = $1 AND field = $2
			ON CONFLICT (role_id, collection, field) DO UPDATE
				SET access = CASE WHEN 'hidden' IN (field_rules.access, excluded.access) THEN 'hidden' ELSE 'read_only' END
			RETURNING role_id)
		UPDATE roles SET version = version + 1, updated_at = now() WHERE id IN (SELECT role_id FROM copied)`,
		collection, rename.From, rename.To)
}

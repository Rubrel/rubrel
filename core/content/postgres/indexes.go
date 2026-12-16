package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/content"
)

// Spec: F-CONT-05, ADR-0078. A field marked "indexed" gets two B-tree indexes on the entries table, one
// on the working copy and one on the published copy, built with CREATE INDEX CONCURRENTLY so that
// writes go on meanwhile. That statement cannot run in a transaction, hence not in a migration: the
// application runs it after a schema change and at startup (SyncIndexes).
//
// The indexes are on an expression, the value of the field with "none" read as JSON null, which is the
// expression the listing sorts on (sortTerm in query.go). Technical.md first thought of a generated
// column, but a stored one rewrites the whole table under an exclusive lock, a virtual one cannot be
// indexed, and one column per field of every collection would pile up in a table all collections share.

// indexLock serializes the instances of a site, so that two of them do not build the same index. The
// value is arbitrary but must stay stable and differ from the other advisory locks.
const indexLock = 7_301_964_130

// indexLockPoll is how often a waiting instance asks for the lock again.
const indexLockPoll = 50 * time.Millisecond

// lockIndexes takes the session lock by asking until it is free, never by waiting inside the database:
// a statement blocked in pg_advisory_lock holds a snapshot, CREATE INDEX CONCURRENTLY run by the holder
// waits for every older snapshot, and PostgreSQL ends one of the two with a deadlock.
func lockIndexes(ctx context.Context, conn *pgxpool.Conn) error {
	for {
		var locked bool
		if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, indexLock).Scan(&locked); err != nil {
			return err
		}
		if locked {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(indexLockPoll):
		}
	}
}

// indexPrefix starts the name of every index this file owns; migration 0014 drops them by it.
const indexPrefix = "entries_ix"

// indexName is the name of the index of a field of a collection: the working copy's is entries_ixd_, the
// published copy's entries_ixp_, then the collection's ID and a digest of the field name, which keeps the
// name short and free of what an identifier may not hold.
func indexName(published bool, collection int64, field string) string {
	kind := "d"
	if published {
		kind = "p"
	}
	digest := sha256.Sum256([]byte(field))
	return indexPrefix + kind + "_" + strconv.FormatInt(collection, 10) + "_" + hex.EncodeToString(digest[:6])
}

// createIndexStatement builds the DDL of one index. DDL takes no parameter, so the text holds the schema
// and the names as quoted identifiers, and the field as a quoted literal. The field comes from the
// content model, whose key pattern only allows letters, digits, "_" and "-", and the collection is an
// integer the database gave: nothing a client sends reaches this text unchecked. It is the only place
// where the SQL text of this package is not constant.
func createIndexStatement(schema, name string, published bool, field string) string {
	path := "ARRAY['" + strings.ReplaceAll(field, "'", "''") + "']::text[]"
	column, where := "data", "deleted_at IS NULL"
	if published {
		column, where = "published_data", "deleted_at IS NULL AND published_revision IS NOT NULL"
	}
	return fmt.Sprintf(`CREATE INDEX CONCURRENTLY %s ON %s (collection_id, (coalesce(%s #> %s, 'null'::jsonb)), id) WHERE %s`,
		pgx.Identifier{name}.Sanitize(), pgx.Identifier{schema, "entries"}.Sanitize(), column, path, where)
}

// dropIndexStatement builds the DDL that drops an index: the names are quoted identifiers, and come from
// pg_class, not from a client.
func dropIndexStatement(schema, name string) string {
	return "DROP INDEX CONCURRENTLY IF EXISTS " + pgx.Identifier{schema, name}.Sanitize()
}

// runDDL runs a statement made by createIndexStatement or dropIndexStatement, the two builders of DDL
// of this package. It is the only call of Exec with text that is not constant (see createIndexStatement).
func runDDL(ctx context.Context, conn *pgxpool.Conn, statement string) error {
	_, err := conn.Exec(ctx, statement)
	return err
}

// SyncIndexes implements content.Repository. An index left invalid by an interrupted build is dropped and
// built again; the ones of fields that are no longer indexed, or of collections that are gone, are dropped.
func (r *Repository) SyncIndexes(ctx context.Context, wanted []content.IndexedField) error {
	conn, err := r.db.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if err := lockIndexes(ctx, conn); err != nil {
		return err
	}
	// The lock is the session's: it must be released even when the context is canceled.
	defer func() { _, _ = conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, indexLock) }()

	var schema string
	if err := conn.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		return err
	}
	build, drop, err := indexPlan(ctx, conn, schema, wanted)
	if err != nil {
		return err
	}
	for _, name := range drop {
		if err := runDDL(ctx, conn, dropIndexStatement(schema, name)); err != nil {
			return fmt.Errorf("drop index %s: %w", name, err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(build)) {
		if err := runDDL(ctx, conn, build[name]); err != nil {
			return fmt.Errorf("create index %s: %w", name, err)
		}
	}
	return nil
}

// indexPlan compares the indexes that exist with the ones wanted: the statements to build the missing
// ones, by name, and the names to drop (stale, or left invalid).
func indexPlan(ctx context.Context, q querier, schema string, wanted []content.IndexedField) (build map[string]string, drop []string, err error) {
	collections, err := readMap[int64](ctx, q, `SELECT handle, id FROM schema_definitions WHERE kind = 'collection'`)
	if err != nil {
		return nil, nil, err
	}
	existing, err := readMap[bool](ctx, q, `SELECT c.relname, i.indisvalid FROM pg_index i
		JOIN pg_class c ON c.oid = i.indexrelid
		WHERE c.relnamespace = current_schema()::regnamespace AND c.relname LIKE 'entries\_ix%'`)
	if err != nil {
		return nil, nil, err
	}
	build = map[string]string{}
	for _, f := range wanted {
		id, ok := collections[f.Collection]
		if !ok {
			continue
		}
		for _, published := range []bool{false, true} {
			name := indexName(published, id, f.Field)
			build[name] = createIndexStatement(schema, name, published, f.Field)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(existing)) {
		if _, keep := build[name]; keep && existing[name] {
			delete(build, name)
		} else {
			drop = append(drop, name)
		}
	}
	return build, drop, nil
}

// readMap reads rows of a text key and a value into a map.
func readMap[V any](ctx context.Context, q querier, query string) (map[string]V, error) {
	rows, _ := q.Query(ctx, query)
	out := map[string]V{}
	var key string
	var value V
	_, err := pgx.ForEachRow(rows, []any{&key, &value}, func() error {
		out[key] = value
		return nil
	})
	return out, err
}

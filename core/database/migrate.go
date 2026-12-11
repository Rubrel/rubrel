// Package database owns the PostgreSQL schema of every component: one embedded migration set, applied
// in name order and recorded in one rubrel_migrations table, so the operator reads a single history.
// Component adapters (core/content/postgres, core/auth/postgres...) add their migrations here, numbered
// after the last one; two changes taking the same number then collide in review, not in production.
package database

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// migrationLock serializes concurrent Migrate and MigrateDown calls, such as two instances starting
// at the same time. The value is arbitrary but must stay stable.
const migrationLock = 7_301_964_117

const migrationsTable = `CREATE TABLE IF NOT EXISTS rubrel_migrations (
	name       text PRIMARY KEY,
	applied_at timestamptz NOT NULL DEFAULT now()
)`

type migration struct {
	name, up, down string
}

// Pool is a PostgreSQL connection pool. Code outside the adapters names it through this alias, so the
// driver stays an import of core/database and the adapters only (depguard, ADR 0002).
type Pool = pgxpool.Pool

// Migrate applies every pending migration in one transaction: either all of them land, or none.
func Migrate(ctx context.Context, db *pgxpool.Pool) error {
	return migrateUp(ctx, db, migrationFiles)
}

func migrateUp(ctx context.Context, db *pgxpool.Pool, files fs.FS) error {
	return inMigrationTx(ctx, db, files, func(tx pgx.Tx, all []migration, applied map[string]bool) error {
		for _, m := range all {
			if !applied[m.name] {
				if err := run(ctx, tx, m.name, m.up, `INSERT INTO rubrel_migrations (name) VALUES ($1)`); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// MigrateDown reverts every applied migration, newest first, in one transaction. Every migration
// ships with its down script: the harness requires reversible migrations (docs/specs/Harness.md).
func MigrateDown(ctx context.Context, db *pgxpool.Pool) error {
	return migrateDown(ctx, db, migrationFiles)
}

func migrateDown(ctx context.Context, db *pgxpool.Pool, files fs.FS) error {
	return inMigrationTx(ctx, db, files, func(tx pgx.Tx, all []migration, applied map[string]bool) error {
		for _, m := range slices.Backward(all) {
			if applied[m.name] {
				if err := run(ctx, tx, m.name, m.down, `DELETE FROM rubrel_migrations WHERE name = $1`); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func run(ctx context.Context, tx pgx.Tx, name, script, record string) error {
	// Without arguments, pgx sends the script with the simple protocol, which allows several statements.
	if _, err := tx.Exec(ctx, script); err != nil {
		return fmt.Errorf("migration %s: %w", name, err)
	}
	_, err := tx.Exec(ctx, record, name)
	return err
}

type migrationStep func(tx pgx.Tx, all []migration, applied map[string]bool) error

func inMigrationTx(ctx context.Context, db *pgxpool.Pool, files fs.FS, step migrationStep) error {
	all, err := loadMigrations(files)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLock); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, migrationsTable); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT name FROM rubrel_migrations`)
		if err != nil {
			return err
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		applied := map[string]bool{}
		for _, name := range names {
			applied[name] = true
		}
		return step(tx, all, applied)
	})
}

// loadMigrations pairs NNNN_name.up.sql with NNNN_name.down.sql, sorted by name.
func loadMigrations(files fs.FS) ([]migration, error) {
	ups, err := fs.Glob(files, "migrations/*.up.sql")
	if err != nil {
		return nil, err
	}
	slices.Sort(ups)
	all := make([]migration, 0, len(ups))
	for _, upPath := range ups {
		name := strings.TrimSuffix(strings.TrimPrefix(upPath, "migrations/"), ".up.sql")
		up, err := fs.ReadFile(files, upPath)
		if err != nil {
			return nil, err
		}
		down, err := fs.ReadFile(files, "migrations/"+name+".down.sql")
		if err != nil {
			return nil, fmt.Errorf("migration %s has no down script: %w", name, err)
		}
		all = append(all, migration{name: name, up: string(up), down: string(down)})
	}
	return all, nil
}

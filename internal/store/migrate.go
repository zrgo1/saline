package store

import (
	"context"
	"embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Files are applied once each, in order of name. The first is version 1. Add a
// file to change the schema, and leave those that were released as they are.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// migrationLock is an arbitrary number that no other lock in the database uses.
const migrationLock = 7_254_663

func migrations() ([]string, error) {
	files, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, file := range files {
		text, err := migrationFiles.ReadFile("migrations/" + file.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, string(text))
	}
	return out, nil
}

// Migrate creates the tables, or brings those of an earlier version up to date.
// It returns the version before and after. Either all changes are made or none.
func Migrate(ctx context.Context, url string) (from, to int, err error) {
	steps, err := migrations()
	if err != nil {
		return 0, 0, err
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return 0, 0, err
	}
	defer conn.Close(ctx)
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		// If two run at once, the second waits and then finds nothing to do.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", migrationLock); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS schema_migrations (
				version integer PRIMARY KEY,
				applied timestamptz NOT NULL DEFAULT now()
			)`); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, versionQuery).Scan(&from); err != nil {
			return err
		}
		to = max(from, len(steps))
		for version := from + 1; version <= len(steps); version++ {
			if _, err := tx.Exec(ctx, steps[version-1]); err != nil {
				return fmt.Errorf("migration %d: %w", version, err)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", version); err != nil {
				return err
			}
		}
		return nil
	})
	return from, to, err
}

const versionQuery = "SELECT coalesce(max(version), 0) FROM schema_migrations"

// checkVersion fails if the database lacks a migration. A newer database is
// fine, so that an old program can run until its replacement has started.
func checkVersion(ctx context.Context, pool *pgxpool.Pool) error {
	steps, err := migrations()
	if err != nil {
		return err
	}
	var version int
	err = pool.QueryRow(ctx, versionQuery).Scan(&version)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "42P01" { // The table does not exist.
		err = nil
	}
	if err != nil {
		return err
	}
	if version < len(steps) {
		return fmt.Errorf("the database is at version %d and this program needs %d: run saline migrate", version, len(steps))
	}
	return nil
}

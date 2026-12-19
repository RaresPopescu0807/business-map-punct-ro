// Command migrate applies a Neon project's migrations: the .sql files of a directory, in
// file-name order, each in its own transaction, skipping those already recorded in
// migrations.applied. A file is named <version>_<name>.sql. It reads only DATABASE_URL,
// never an .env file.
//
//	DATABASE_URL=postgres://... migrate neon/migrations
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if len(os.Args) != 2 || databaseURL == "" {
		fmt.Fprintln(os.Stderr, "usage: DATABASE_URL=<url> migrate <directory>")
		os.Exit(2)
	}
	if err := migrate(context.Background(), databaseURL, os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

const setup = `
CREATE SCHEMA IF NOT EXISTS migrations;
CREATE TABLE IF NOT EXISTS migrations.applied (
    version TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- One-time: takes over the list the previous migration tool kept, then drops it.
DO $$
BEGIN
  IF to_regclass('supabase_migrations.schema_migrations') IS NOT NULL THEN
    INSERT INTO migrations.applied (version, name)
      SELECT version, coalesce(name, '') FROM supabase_migrations.schema_migrations
      ON CONFLICT DO NOTHING;
    DROP SCHEMA supabase_migrations CASCADE;
  END IF;
END $$;`

func migrate(ctx context.Context, databaseURL, directory string) error {
	files, err := filepath.Glob(filepath.Join(directory, "*.sql"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no .sql files in %s", directory)
	}
	sort.Strings(files)

	connection, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer connection.Close(ctx)
	if _, err := connection.Exec(ctx, setup); err != nil {
		return fmt.Errorf("set up migrations.applied: %w", err)
	}
	rows, _ := connection.Query(ctx, "SELECT version FROM migrations.applied")
	applied, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	done := map[string]bool{}
	for _, version := range applied {
		done[version] = true
	}

	for _, file := range files {
		version, name, ok := strings.Cut(strings.TrimSuffix(filepath.Base(file), ".sql"), "_")
		if !ok {
			return fmt.Errorf("%s: not named <version>_<name>.sql", file)
		}
		if done[version] {
			continue
		}
		if err := apply(ctx, connection, file, version, name); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(file), err)
		}
		fmt.Println("applied", filepath.Base(file))
	}
	return nil
}

// apply runs a migration and records it, both or neither.
func apply(ctx context.Context, connection *pgx.Conn, file, version, name string) error {
	statements, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, connection, func(tx pgx.Tx) error {
		// Without arguments the file goes as one simple query, which may hold many statements.
		if _, err := tx.Exec(ctx, string(statements)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO migrations.applied (version, name) VALUES ($1, $2)", version, name)
		return err
	})
}

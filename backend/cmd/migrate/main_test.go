package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Needs an empty scratch database in MIGRATE_TEST_DATABASE_URL; it creates and drops schemas.
func TestMigrate(t *testing.T) {
	databaseURL := os.Getenv("MIGRATE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("MIGRATE_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	connection, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close(ctx)
	exec := func(sql string) {
		t.Helper()
		if _, err := connection.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`DROP SCHEMA IF EXISTS migrations, migrate_test, supabase_migrations CASCADE;
		CREATE SCHEMA supabase_migrations;
		CREATE TABLE supabase_migrations.schema_migrations (version TEXT PRIMARY KEY, statements TEXT[], name TEXT);
		INSERT INTO supabase_migrations.schema_migrations VALUES ('1', NULL, 'old')`)
	defer exec(`DROP SCHEMA IF EXISTS migrations, migrate_test, supabase_migrations CASCADE`)

	directory := t.TempDir()
	write := func(name, sql string) {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(sql), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("1_old.sql", "SELECT 1/0;") // recorded by the previous tool, so never run
	write("2_schema.sql", "CREATE SCHEMA migrate_test; CREATE TABLE migrate_test.t (n INT);")
	write("3_row.sql", "INSERT INTO migrate_test.t VALUES (1);\nCREATE FUNCTION migrate_test.f() RETURNS INT LANGUAGE sql AS $$ SELECT 1; SELECT 2 $$;")
	if err := migrate(ctx, databaseURL, directory); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, databaseURL, directory); err != nil { // nothing left to apply
		t.Fatal(err)
	}
	var applied string
	var rowCount int
	var oldTool *string
	err = connection.QueryRow(ctx, `SELECT string_agg(version || ':' || name, ',' ORDER BY version),
		(SELECT count(*) FROM migrate_test.t), to_regclass('supabase_migrations.schema_migrations')::text
		FROM migrations.applied`).Scan(&applied, &rowCount, &oldTool)
	if err != nil {
		t.Fatal(err)
	}
	if applied != "1:old,2:schema,3:row" || rowCount != 1 || oldTool != nil {
		t.Errorf("applied %s, %d rows, old table %v", applied, rowCount, oldTool)
	}

	// A failing migration leaves nothing behind, and is not recorded.
	write("4_broken.sql", "INSERT INTO migrate_test.t VALUES (2); SELECT 1/0;")
	if err := migrate(ctx, databaseURL, directory); err == nil || !strings.Contains(err.Error(), "4_broken.sql") {
		t.Fatalf("broken migration: %v", err)
	}
	if err := connection.QueryRow(ctx, `SELECT (SELECT count(*) FROM migrate_test.t) + (SELECT count(*) FROM migrations.applied WHERE version = '4')`).Scan(&rowCount); err != nil || rowCount != 1 {
		t.Errorf("after the broken migration: %d, %v", rowCount, err)
	}
}

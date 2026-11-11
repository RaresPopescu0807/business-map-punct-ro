package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

// Open connects to the database and checks the connection. Its statements are not cut off
// by the server's statement_timeout (2 minutes on Supabase): loading the companies and
// rebuilding their indexes may take longer, and stopping halfway leaves the table empty.
func Open(ctx context.Context, databaseURL string) (*sqlx.DB, error) {
	pgxConfig, err := pgxConnConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	withoutTimeout := stdlib.OptionAfterConnect(func(ctx context.Context, connection *pgx.Conn) error {
		_, err := connection.Exec(ctx, "SET statement_timeout = 0")
		return err
	})
	database := sqlx.NewDb(stdlib.OpenDB(*pgxConfig, withoutTimeout), "pgx")
	if err := database.PingContext(ctx); err != nil {
		database.Close()
		return nil, fmt.Errorf("connect to db: %w", err)
	}
	return database, nil
}

func pgxConnConfig(databaseURL string) (*pgx.ConnConfig, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("database URL is required")
	}
	pgxConfig, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse db url: %w", err)
	}
	// Supabase's Supavisor transaction pooler does not keep prepared statements.
	pgxConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	return pgxConfig, nil
}

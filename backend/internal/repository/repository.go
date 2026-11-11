// Package repository is the pipeline's access to the database, with one file per table
// it uses. The web app reads the database directly from Supabase, through the functions
// in supabase/migrations, so nothing here serves it.
package repository

import (
	"context"

	"github.com/jmoiron/sqlx"
)

type Repository struct {
	db             *sqlx.DB
	companiesTable string // table name; tests use a temporary copy
}

func New(database *sqlx.DB) *Repository {
	return &Repository{db: database, companiesTable: "public.companies"}
}

// inTransaction runs transactionBody in a transaction, committed when it succeeds.
func (repo *Repository) inTransaction(ctx context.Context, transactionBody func(transaction *sqlx.Tx) error) error {
	transaction, err := repo.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	if err := transactionBody(transaction); err != nil {
		_ = transaction.Rollback()
		return err
	}
	return transaction.Commit()
}

// databaseSize returns the human-readable size of the database. The Supabase free tier
// becomes read-only above 500 MB, so RecreateCompanies prints it before and after.
func (repo *Repository) databaseSize(ctx context.Context) string {
	var prettySize string
	if err := repo.db.GetContext(ctx, &prettySize, `SELECT pg_size_pretty(pg_database_size(current_database()))`); err != nil {
		return "unknown (" + err.Error() + ")"
	}
	return prettySize
}

// Package repository is the pipeline's access to the databases, with one file per table
// it uses: the companies project's companies table (companies.go) and past names and seats
// (company_years.go), and the map project's filter copy (company_filters.go). The web app
// reads them directly, through the functions in companies/migrations and neon/migrations,
// so nothing here serves it.
package repository

import (
	"context"

	"github.com/jmoiron/sqlx"
)

type Repository struct {
	db             *sqlx.DB // the map project's database
	companiesDB    *sqlx.DB // the companies project's database
	companiesTable string   // table names; tests use temporary copies
	yearsTable     string
}

func New(mapDB, companiesDB *sqlx.DB) *Repository {
	return &Repository{db: mapDB, companiesDB: companiesDB, companiesTable: "public.companies", yearsTable: "public.company_years"}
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

// databaseSize returns the human-readable size of database. Neon's Free plan stops writes
// above 1 GB a project, so the loads print it before and after.
func databaseSize(ctx context.Context, database *sqlx.DB) string {
	var prettySize string
	if err := database.GetContext(ctx, &prettySize, `SELECT pg_size_pretty(pg_database_size(current_database()))`); err != nil {
		return "unknown (" + err.Error() + ")"
	}
	return prettySize
}

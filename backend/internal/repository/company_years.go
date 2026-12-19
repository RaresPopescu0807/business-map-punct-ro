package repository

import (
	"context"
	"fmt"
	"time"
)

// pastYearRow is a row of the companies project's public.company_years: a company's name and
// seat at the end of a past year in which either differed from today's, NULL for the other.
type pastYearRow struct {
	CUI         int32  `db:"cui"`
	Year        int16  `db:"an"`
	Name        string `db:"denumire,null"`
	FullAddress string `db:"adresa_completa,null"`
}

// RecreateCompanyYears empties the companies project's past names and seats and loads those
// of pastYears that have either.
func (repo *Repository) RecreateCompanyYears(ctx context.Context, pastYears []CompanyYear) error {
	var rows []pastYearRow
	for _, pastYear := range pastYears {
		if pastYear.Name != "" || pastYear.FullAddress != "" {
			rows = append(rows, pastYearRow{pastYear.CUI, pastYear.Year, pastYear.Name, pastYear.FullAddress})
		}
	}
	loadStarted := time.Now()
	if _, err := repo.companiesDB.ExecContext(ctx, "TRUNCATE "+repo.yearsTable); err != nil {
		return fmt.Errorf("empty %s: %w", repo.yearsTable, err)
	}
	connection, err := repo.companiesDB.Conn(ctx)
	if err != nil {
		return err
	}
	loadedCount, err := copyRows(ctx, repo, connection, repo.yearsTable, rows)
	connection.Close()
	if err != nil {
		return fmt.Errorf("load past names and seats: %w", err)
	}
	if _, err := repo.companiesDB.ExecContext(ctx, "ANALYZE "+repo.yearsTable); err != nil {
		return fmt.Errorf("analyze %s: %w", repo.yearsTable, err)
	}
	names, addresses := 0, 0
	for _, row := range rows {
		names += min(len(row.Name), 1)
		addresses += min(len(row.FullAddress), 1)
	}
	fmt.Printf("    loaded %d past years (%d names, %d seats) in %v\n", loadedCount, names, addresses, time.Since(loadStarted).Round(time.Second))
	fmt.Printf("    database size after: %s\n", databaseSize(ctx, repo.companiesDB))
	return nil
}

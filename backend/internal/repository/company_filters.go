package repository

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
)

// private.company_filters is a compact copy of the columns the web app's filters compare,
// one row per company, which the filter functions scan instead of public.companies (see
// supabase/migrations/20261020000005_compact_filters.sql). It is a materialized view of
// companies, refreshed with its lookup private.company_places, so it changes only when the
// snapshot refreshes it: the map snapshot is read from it in the same run, and both
// show the same companies.

// MapLocation is a point on the map: the companies placed there, and their totals.
type MapLocation struct {
	Lon, Lat  int32 // micro-degrees
	Companies int32
	Turnover  int64
	Employees int64
}

// RefreshCompanyFilters rebuilds the copy from companies. A refresh writes the new copy
// before it drops the old one, and the two would take the database close to the 500 MB
// of the free tier, so the copy is emptied first: the web app's filters fail until it is
// rebuilt, for about as long as the rebuild takes.
func (repo *Repository) RefreshCompanyFilters(ctx context.Context) error {
	for _, transactionStatements := range [][]string{
		{`REFRESH MATERIALIZED VIEW private.company_filters WITH NO DATA`},
		{
			`REFRESH MATERIALIZED VIEW private.company_places`,
			`REFRESH MATERIALIZED VIEW private.company_filters`,
		},
	} {
		err := repo.inTransaction(ctx, func(transaction *sqlx.Tx) error {
			for _, statement := range transactionStatements {
				if _, err := transaction.ExecContext(ctx, statement); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("refresh company filters: %w", err)
		}
	}
	return nil
}

// MapLocations returns every location with placed companies, by longitude then latitude.
func (repo *Repository) MapLocations(ctx context.Context) ([]MapLocation, error) {
	var locations []MapLocation
	err := repo.db.SelectContext(ctx, &locations, `
		SELECT lon, lat, count(*) AS companies, sum(cifra_afaceri) AS turnover,
		       sum(numar_salariati) AS employees
		FROM private.company_filters
		WHERE lat <> 0 AND lon <> 0
		GROUP BY lon, lat
		ORDER BY lon, lat`)
	if err != nil {
		return nil, fmt.Errorf("query map locations: %w", err)
	}
	return locations, nil
}

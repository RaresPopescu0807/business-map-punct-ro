package repository

import (
	"cmp"
	"context"
	"fmt"
	"slices"
)

// private.company_filters is a compact copy of the columns the web app's filters compare,
// one row per company and year the map shows, which the filter functions scan instead of
// public.companies (see supabase/migrations/20261119000001_company_years.sql). The import
// recreates it after the companies, and the snapshot of each year is read from it, so the
// map and the filters show the same companies.

// CompanyYear is a company in one of the years the map shows: a row of the filter copy,
// with the year's numbers and where the company was at the end of it. The fields tagged
// db:"-" are the rest of its address, for the geocoder.
type CompanyYear struct {
	CUI       int32  `db:"cui"`
	Year      int16  `db:"an"`
	Turnover  int64  `db:"cifra_afaceri"`
	NetResult int64  `db:"rezultat_net"`
	Employees int32  `db:"numar_salariati"`
	Debts     int64  `db:"datorii"`    // stored in thousands of RON
	Flags     int16  `db:"anaf_flags"` // ANAF* bits: ANAF's answer in the latest year, the register's state in a past one; and NegativeEquity
	CAEN      string `db:"caen_code"`
	LegalForm string `db:"forma_juridica"`
	County    string `db:"judet"`
	Locality  string `db:"localitate"`
	Sector    int16  `db:"sector"`
	Lat       int32  `db:"lat"` // micro-degrees, 0 when not placed
	Lon       int32  `db:"lon"`

	Street       string `db:"-"`
	StreetNumber string `db:"-"`
	Block        string `db:"-"`
	PostalCode   string `db:"-"`
}

// MapLocation is a point on the map: the companies placed there, and their totals.
type MapLocation struct {
	Lon, Lat  int32 // micro-degrees
	Companies int32
	Turnover  int64
	Employees int64
	NetResult int64 `db:"net_result"`
	Debts     int64 // thousands of RON
}

// RecreateCompanyFilters empties the filter copy and loads into it the latest year of the
// companies that filed for it, and pastYears. Every year takes the company's current legal
// form, CAEN code and ownership, and a past year its VAT registration on 31 December from
// ANAF's VAT periods. The copy is emptied first, so that the old and the new one never take
// space at once: the web app's filters find nothing until it is loaded.
//
// Each year goes through a temporary table, where the database looks up the row's place
// and CAEN sections, and is stored ordered by location: a year's rows are together, and
// the index on (an, lon) finds a year, or a point in it, without reading the others.
func (repo *Repository) RecreateCompanyFilters(ctx context.Context, companies []Company, pastYears []CompanyYear) error {
	latest := latestCompanyYears(companies)
	companyYears := append(latest, pastYears...)
	companyIndex := make(map[int32]int, len(companies))
	for i, company := range companies {
		companyIndex[company.CUI] = i
	}
	for i := range companyYears {
		row, company := &companyYears[i], &companies[companyIndex[companyYears[i].CUI]]
		row.CAEN, row.LegalForm = company.CAEN, company.LegalForm
		row.Flags |= company.ANAFFlags & ANAFOwnership
		if i >= len(latest) && company.VATRegisteredOn(fmt.Sprintf("%d-12-31", row.Year)) {
			row.Flags |= ANAFVAT
		}
	}
	slices.SortStableFunc(companyYears, func(first, second CompanyYear) int { return cmp.Compare(first.Year, second.Year) })

	connection, err := repo.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer connection.Close()
	exec := func(statement string, args ...any) error {
		_, err := connection.ExecContext(ctx, statement, args...)
		return err
	}
	if err := exec(`TRUNCATE private.company_filters, private.company_places, private.company_filter_years RESTART IDENTITY`); err != nil {
		return fmt.Errorf("empty the filter copy: %w", err)
	}
	if err := exec(`CREATE TEMP TABLE company_year_rows (cui INTEGER, an SMALLINT, cifra_afaceri BIGINT,
		rezultat_net BIGINT, numar_salariati INTEGER, datorii BIGINT, anaf_flags SMALLINT, caen_code TEXT, forma_juridica TEXT,
		judet TEXT, localitate TEXT, sector SMALLINT, lat INTEGER, lon INTEGER)`); err != nil {
		return err
	}
	defer connection.ExecContext(context.WithoutCancel(ctx), `DROP TABLE company_year_rows`)

	for start, end := 0, 0; start < len(companyYears); start = end {
		year := companyYears[start].Year
		for end < len(companyYears) && companyYears[end].Year == year {
			end++
		}
		yearRows := companyYears[start:end]
		if err := exec(`TRUNCATE company_year_rows`); err != nil {
			return err
		}
		if _, err := copyRows(ctx, repo, connection, "company_year_rows", yearRows); err != nil {
			return fmt.Errorf("load %d: %w", year, err)
		}
		err := exec(`INSERT INTO private.company_places (judet, localitate)
			SELECT DISTINCT judet, localitate FROM company_year_rows
			ON CONFLICT (judet, localitate) DO NOTHING`)
		if err == nil {
			err = exec(insertCompanyFilters)
		}
		if err == nil {
			err = exec(`INSERT INTO private.company_filter_years (an) VALUES ($1)`, year)
		}
		if err != nil {
			return fmt.Errorf("store %d: %w", year, err)
		}
		fmt.Printf("    %d: %d companies\n", year, len(yearRows))
	}
	// VACUUM, not only ANALYZE: the index on (an, lon) skips only the pages it has summarized.
	if err := exec(`VACUUM (ANALYZE) private.company_filters, private.company_places`); err != nil {
		return err
	}
	fmt.Printf("    database size after: %s\n", repo.databaseSize(ctx))
	return nil
}

// insertCompanyFilters adds the rows of company_year_rows to the filter copy. A missing
// code, sector or section is stored as 0 or ' ' rather than NULL, which keeps the rows
// smaller: a row without NULLs needs no null bitmap. Debts are rounded to thousands of RON.
const insertCompanyFilters = `
	INSERT INTO private.company_filters (cifra_afaceri, rezultat_net, cui, lon, lat, place_id,
		numar_salariati, datorii, an, caen, sector, anaf_flags, caen_section_rev2, caen_section_rev3, forma_juridica)
	SELECT y.cifra_afaceri, y.rezultat_net, y.cui, y.lon, y.lat, p.id, y.numar_salariati,
	       round(LEAST(GREATEST(y.datorii, 0), 2147483647000) / 1000.0)::INTEGER, y.an,
	       CASE WHEN y.caen_code ~ '^[0-9]{4}$' THEN y.caen_code::SMALLINT ELSE 0 END,
	       y.sector, y.anaf_flags,
	       COALESCE(rev2.section_code, ' ')::"char", COALESCE(rev3.section_code, ' ')::"char",
	       y.forma_juridica
	FROM company_year_rows y
	JOIN private.company_places p ON p.judet = y.judet AND p.localitate = y.localitate
	LEFT JOIN public.caen_codes rev2 ON rev2.code = y.caen_code AND rev2.version = 2
	LEFT JOIN public.caen_codes rev3 ON rev3.code = y.caen_code AND rev3.version = 3
	ORDER BY y.lon, y.lat`

// latestCompanyYears returns the companies that filed for the latest year, as rows of it,
// with ANAF's flags.
func latestCompanyYears(companies []Company) []CompanyYear {
	var latestYear int16
	for _, company := range companies {
		latestYear = max(latestYear, company.FinancialYear)
	}
	var latest []CompanyYear
	for _, company := range companies {
		if company.FinancialYear == latestYear {
			row := CompanyYear{
				CUI: company.CUI, Year: company.FinancialYear, Turnover: company.Turnover, NetResult: company.NetResult,
				Employees: company.Employees, Debts: company.Debts, Flags: company.ANAFFlags, County: company.County,
				Locality: company.Locality, Sector: company.Sector, Lat: company.Lat, Lon: company.Lon,
			}
			if company.Equity < 0 {
				row.Flags |= NegativeEquity
			}
			latest = append(latest, row)
		}
	}
	return latest
}

// MapYears returns the years in the filter copy, oldest first.
func (repo *Repository) MapYears(ctx context.Context) ([]int16, error) {
	var years []int16
	if err := repo.db.SelectContext(ctx, &years, `SELECT an FROM private.company_filter_years ORDER BY an`); err != nil {
		return nil, fmt.Errorf("query map years: %w", err)
	}
	return years, nil
}

// MapLocations returns every location with placed companies in year, by longitude then
// latitude.
func (repo *Repository) MapLocations(ctx context.Context, year int16) ([]MapLocation, error) {
	var locations []MapLocation
	err := repo.db.SelectContext(ctx, &locations, `
		SELECT lon, lat, count(*) AS companies, sum(cifra_afaceri) AS turnover,
		       sum(numar_salariati) AS employees, sum(rezultat_net) AS net_result, sum(datorii) AS debts
		FROM private.company_filters
		WHERE an = $1 AND lat <> 0 AND lon <> 0
		GROUP BY lon, lat
		ORDER BY lon, lat`, year)
	if err != nil {
		return nil, fmt.Errorf("query map locations: %w", err)
	}
	return locations, nil
}

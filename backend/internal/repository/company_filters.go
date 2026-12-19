package repository

import (
	"cmp"
	"context"
	"fmt"
	"slices"
)

// private.company_filters is a compact copy of the columns the web app's filters compare,
// one row per company and year the map shows, which the filter functions scan instead of
// public.companies (see neon/migrations/20261119000001_company_years.sql). The import
// recreates it after the companies, and the snapshot of each year is read from it, so the
// map and the filters show the same companies.

// Place is where the geocoder found a company: the register's county, and the OSM commune,
// town or city and the village or sector in it. The place filters and the place search
// compare these names. The centres are in micro-degrees, 0 when unknown.
type Place struct {
	County     string
	UAT        string // "" when the locality was not found
	UATKind    int16  // address.UATKind
	Settlement string // "" when the register names none
	// The UAT's namesake settlement, where the map writes its name, and the settlement.
	UATLon, UATLat, Lon, Lat int32
}

// placeRow is a row of private.company_places: a Place. The companies in it each year, which
// rank the place search's results, are counted into private.company_place_years.
type placeRow struct {
	ID         int32  `db:"id"`
	County     string `db:"judet"`
	UAT        string `db:"uat"`
	UATKind    int16  `db:"uat_kind"`
	Settlement string `db:"settlement"`
	UATLon     int32  `db:"uat_lon"`
	UATLat     int32  `db:"uat_lat"`
	Lon        int32  `db:"lon"`
	Lat        int32  `db:"lat"`
}

// CompanyYear is a company in one of the years the map shows: a row of the filter copy,
// with the year's numbers and CAEN code, and where the company was at the end of it. The
// fields tagged db:"-" are the rest of its address, for the geocoder, and what the companies
// project keeps of the year (RecreateCompanyYears).
type CompanyYear struct {
	CUI       int32  `db:"cui"`
	Year      int16  `db:"an"`
	Turnover  int64  `db:"cifra_afaceri"`
	NetResult int64  `db:"rezultat_net"`
	Employees int32  `db:"numar_salariati"`
	Debts     int64  `db:"datorii"`    // stored in thousands of RON
	Flags     int16  `db:"anaf_flags"` // ANAF* bits: ANAF's answer in the latest year, the register's state and ANAF's dates at 31 December in a past one; and NegativeEquity
	CAEN      string `db:"caen_code"` // the year's statement's in a past year, else the company's
	LegalForm string `db:"forma_juridica"`
	PlaceID   int32  `db:"place_id"`
	Sector    int16  `db:"sector"`
	Lat       int32  `db:"lat"` // micro-degrees, 0 when not placed
	Lon       int32  `db:"lon"`

	Place        Place  `db:"-"` // set by the geocoder
	Name         string `db:"-"` // the year's name, only when it is not today's
	FullAddress  string `db:"-"` // the year's display address, only while it is another place than today's
	County       string `db:"-"`
	Locality     string `db:"-"`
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
// form and ownership. The latest year takes its current CAEN code, and a past year the code
// of its statement, or the current one when it has none, and ANAF's state on 31 December
// (Company.FlagsOn). The copy is emptied first, so that the old and the new one never take
// space at once: the web app's filters find nothing until it is loaded.
//
// The places are stored first, with the ids the rows refer to. Each year goes through a
// temporary table, where the database looks up the row's CAEN sections, and is stored
// ordered by location: a year's rows are together, and the index on (an, lon) finds a
// year, or a point in it, without reading the others. Last, the companies of each place in
// each year are counted.
func (repo *Repository) RecreateCompanyFilters(ctx context.Context, companies []Company, pastYears []CompanyYear) error {
	latest := latestCompanyYears(companies)
	companyYears := append(latest, pastYears...)
	companyIndex := make(map[int32]int, len(companies))
	for i, company := range companies {
		companyIndex[company.CUI] = i
	}
	for i := range companyYears {
		row, company := &companyYears[i], &companies[companyIndex[companyYears[i].CUI]]
		row.LegalForm = company.LegalForm
		row.Flags |= company.ANAFFlags & ANAFOwnership
		if i < len(latest) || row.CAEN == "" {
			row.CAEN = company.CAEN
		}
		if i >= len(latest) {
			row.Flags |= company.FlagsOn(fmt.Sprintf("%d-12-31", row.Year))
		}
	}
	placeRows := numberPlaces(companyYears)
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
	if err := exec(`TRUNCATE private.company_filters, private.company_places, private.company_place_years, private.company_filter_years RESTART IDENTITY`); err != nil {
		return fmt.Errorf("empty the filter copy: %w", err)
	}
	if _, err := copyRows(ctx, repo, connection, "private.company_places", placeRows); err != nil {
		return fmt.Errorf("store places: %w", err)
	}
	if err := exec(`CREATE TEMP TABLE company_year_rows (cui INTEGER, an SMALLINT, cifra_afaceri BIGINT,
		rezultat_net BIGINT, numar_salariati INTEGER, datorii BIGINT, anaf_flags SMALLINT, caen_code TEXT, forma_juridica TEXT,
		place_id INTEGER, sector SMALLINT, lat INTEGER, lon INTEGER)`); err != nil {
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
		err := exec(insertCompanyFilters)
		if err == nil {
			err = exec(`INSERT INTO private.company_filter_years (an) VALUES ($1)`, year)
		}
		if err != nil {
			return fmt.Errorf("store %d: %w", year, err)
		}
		fmt.Printf("    %d: %d companies\n", year, len(yearRows))
	}
	if err := exec(`INSERT INTO private.company_place_years (place_id, an, companies)
		SELECT place_id, an, count(*) FROM private.company_filters GROUP BY place_id, an`); err != nil {
		return fmt.Errorf("count the companies of each place: %w", err)
	}
	// VACUUM, not only ANALYZE: the index on (an, lon) skips only the pages it has summarized.
	if err := exec(`VACUUM (ANALYZE) private.company_filters, private.company_places, private.company_place_years`); err != nil {
		return err
	}
	fmt.Printf("    database size after: %s\n", databaseSize(ctx, repo.db))
	return nil
}

// numberPlaces sets each row's PlaceID and returns the places, numbered from 1.
func numberPlaces(companyYears []CompanyYear) []placeRow {
	placeIDs := map[Place]int32{}
	var placeRows []placeRow
	for i := range companyYears {
		row := &companyYears[i]
		id, known := placeIDs[row.Place]
		if !known {
			id = int32(len(placeRows) + 1)
			placeIDs[row.Place] = id
			place := row.Place
			placeRows = append(placeRows, placeRow{ID: id, County: place.County, UAT: place.UAT, UATKind: place.UATKind,
				Settlement: place.Settlement, UATLon: place.UATLon, UATLat: place.UATLat, Lon: place.Lon, Lat: place.Lat})
		}
		row.PlaceID = id
	}
	return placeRows
}

// insertCompanyFilters adds the rows of company_year_rows to the filter copy. A missing
// code, sector or section is stored as 0 or ' ' rather than NULL, which keeps the rows
// smaller: a row without NULLs needs no null bitmap. Debts are rounded to thousands of RON.
const insertCompanyFilters = `
	INSERT INTO private.company_filters (cifra_afaceri, rezultat_net, cui, lon, lat, place_id,
		numar_salariati, datorii, an, caen, sector, anaf_flags, caen_section_rev2, caen_section_rev3, forma_juridica)
	SELECT y.cifra_afaceri, y.rezultat_net, y.cui, y.lon, y.lat, y.place_id, y.numar_salariati,
	       round(LEAST(GREATEST(y.datorii, 0), 2147483647000) / 1000.0)::INTEGER, y.an,
	       CASE WHEN y.caen_code ~ '^[0-9]{4}$' THEN y.caen_code::SMALLINT ELSE 0 END,
	       y.sector, y.anaf_flags,
	       COALESCE(rev2.section_code, ' ')::"char", COALESCE(rev3.section_code, ' ')::"char",
	       y.forma_juridica
	FROM company_year_rows y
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
				Employees: company.Employees, Debts: company.Debts, Flags: company.ANAFFlags, Place: company.Place,
				Sector: company.Sector, Lat: company.Lat, Lon: company.Lon,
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

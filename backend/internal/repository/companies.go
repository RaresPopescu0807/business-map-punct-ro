package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx/reflectx"
)

// public.companies, in the companies project, holds every company the map shows, in any of
// its years. The import recreates it once a year (see RecreateCompanies); the map's points
// and filters read each year from the map project's private.company_filters
// (company_filters.go).

// Company is one companies row: the company from the register and its latest financial
// statement, and where the geocoder placed it. Each field's db tag names its column; a
// field tagged "null" stores its zero value as NULL.
type Company struct {
	CUI              int32  `db:"cui"`
	Name             string `db:"denumire"`
	RegistrationCode string `db:"nr_reg_com"`
	RegisteredOn     string `db:"data_inmatriculare,null"` // YYYY-MM-DD
	LegalForm        string `db:"forma_juridica"`
	CAEN             string `db:"caen_code,null"`
	County           string `db:"judet"`
	Locality         string `db:"localitate"`
	Sector           int16  `db:"sector,null"`
	FullAddress      string `db:"adresa_completa"`
	FinancialYear    int16  `db:"an_financiar"`
	Turnover         int64  `db:"cifra_afaceri"`
	NetResult        int64  `db:"rezultat_net"`
	Employees        int32  `db:"numar_salariati"`
	FixedAssets      int64  `db:"active_imobilizate,null"` // the balance sheet of the same statement
	CurrentAssets    int64  `db:"active_circulante,null"`
	Debts            int64  `db:"datorii,null"`
	Equity           int64  `db:"capitaluri_proprii,null"`
	Revenue          int64  `db:"venituri_totale,null"`
	Expenses         int64  `db:"cheltuieli_totale,null"`
	Lat              int32  `db:"latitude"`          // micro-degrees, 0 when not placed
	Lon              int32  `db:"longitude"`         // micro-degrees, 0 when not placed
	GeocodePrecision int16  `db:"geocode_precision"` // 0 when not placed

	ANAFFlags     int16  `db:"anaf_flags"`             // the ANAF* bits below, 0 without ANAF
	ANAFCheckedOn string `db:"anaf_verificat_la,null"` // YYYY-MM-DD
	MapYears      int16  `db:"ani"`                    // the years on the map, a bit each (YearBit)

	// ANAF's dates, for the state at the end of past years (FlagsOn).
	VATPeriods      []DateRange `db:"-"` // VAT registrations
	Inactive        DateRange   `db:"-"` // the latest fiscal inactivity
	VATOnCollection DateRange   `db:"-"` // the latest VAT on collection
	EFacturaSince   string      `db:"-"` // in RO e-Factura since, YYYY-MM-DD

	FiscalDomicile string `db:"-"` // only when it is not the seat, for the geocoder and its report
	Place          Place  `db:"-"` // set by the geocoder

	// The rest of the register address, for the geocoder; only FullAddress is stored.
	Street       string `db:"-"`
	StreetNumber string `db:"-"`
	Block        string `db:"-"`
	PostalCode   string `db:"-"`
}

// DateRange runs from From to To (YYYY-MM-DD); To is "" while it lasts, and From "" for none.
type DateRange struct{ From, To string }

// Covers reports whether the range covers date (YYYY-MM-DD).
func (period DateRange) Covers(date string) bool {
	return period.From != "" && period.From <= date && (period.To == "" || period.To > date)
}

// VATRegisteredOn reports whether ANAF's VAT registrations cover date (YYYY-MM-DD).
func (company *Company) VATRegisteredOn(date string) bool {
	return slices.ContainsFunc(company.VATPeriods, func(period DateRange) bool { return period.Covers(date) })
}

// FlagsOn returns the ANAF* bits ANAF's dates give on date (YYYY-MM-DD): found, VAT, fiscally
// inactive, RO e-Factura and VAT on collection. ANAF gives only the latest inactivity and VAT on
// collection, so an earlier one is missed.
func (company *Company) FlagsOn(date string) (flags int16) {
	if company.ANAFFlags&ANAFFound == 0 {
		return 0
	}
	for _, bit := range []struct {
		set  bool
		flag int16
	}{
		{true, ANAFFound},
		{company.VATRegisteredOn(date), ANAFVAT},
		{company.Inactive.Covers(date), ANAFInactive},
		{company.EFacturaSince != "" && company.EFacturaSince <= date, ANAFEFactura},
		{company.VATOnCollection.Covers(date), ANAFVATOnCollection},
	} {
		if bit.set {
			flags |= bit.flag
		}
	}
	return flags
}

// FirstMapYear is the year of the lowest bit of Company.MapYears, which has room for 15 years.
const FirstMapYear = 2021

// YearBit is year's bit in Company.MapYears, 0 for a year it has no room for.
func YearBit(year int16) int16 {
	if year < FirstMapYear || year >= FirstMapYear+15 {
		return 0
	}
	return 1 << (year - FirstMapYear)
}

// The bits of Company.ANAFFlags. web/src/lib/types.ts repeats them.
const (
	ANAFFound int16 = 1 << iota
	ANAFVAT
	ANAFInactive
	ANAFStruckOff
	ANAFSuspended
	ANAFWindingUp
	ANAFEFactura
	ANAFVATOnCollection
	ANAFPlacedAtFiscalDomicile // set by the geocoder
	ANAFForeignCapital         // owned wholly or partly by foreign private capital
	ANAFStateCapital           // owned wholly or partly by the state
	NegativeEquity             // the year's statement has negative equity; only in the filter copy

	ANAFOwnership    = ANAFForeignCapital | ANAFStateCapital
	ANAFNotOperating = ANAFInactive | ANAFStruckOff | ANAFSuspended | ANAFWindingUp
)

// columnFields are the fields of the row type T that have a column, in order, as the sqlx
// mapper reads their tags. The mapper leaves a nil for a field tagged db:"-".
func columnFields[T any](repo *Repository) []*reflectx.FieldInfo {
	return slices.DeleteFunc(slices.Clone(repo.db.Mapper.TypeMap(reflect.TypeFor[T]()).Tree.Children),
		func(columnField *reflectx.FieldInfo) bool { return columnField == nil })
}

// columnValues returns row's values in the order of columnFields.
func columnValues[T any](columnFields []*reflectx.FieldInfo, row *T) []any {
	rowStruct := reflect.ValueOf(row).Elem()
	values := make([]any, len(columnFields))
	for i, columnField := range columnFields {
		fieldValue := rowStruct.FieldByIndex(columnField.Index)
		if _, nullable := columnField.Options["null"]; !nullable || !fieldValue.IsZero() {
			values[i] = fieldValue.Interface()
		}
	}
	return values
}

// RecreateCompanies empties the companies table and loads companies into it, each with the
// years it is on the map: its latest statement's and pastYears'. Then it recreates the past
// names and seats (RecreateCompanyYears). The secondary indexes are dropped during the load
// and rebuilt after, which is faster than updating them row by row, and emptying the table
// frees its space at once. While it loads, the web app's search and company details, which
// read the table, find nothing.
func (repo *Repository) RecreateCompanies(ctx context.Context, companies []Company, pastYears []CompanyYear) error {
	if err := setMapYears(companies, pastYears); err != nil {
		return err
	}
	fmt.Printf("    database size before: %s\n", databaseSize(ctx, repo.companiesDB))
	err := repo.withoutCompanyIndexes(ctx, func() error {
		if _, err := repo.companiesDB.ExecContext(ctx, "TRUNCATE "+repo.companiesTable); err != nil {
			return fmt.Errorf("empty %s: %w", repo.companiesTable, err)
		}
		loadStarted := time.Now()
		connection, err := repo.companiesDB.Conn(ctx)
		if err != nil {
			return err
		}
		defer connection.Close()
		loadedCount, err := copyRows(ctx, repo, connection, repo.companiesTable, companies)
		if err != nil {
			return fmt.Errorf("load companies: %w", err)
		}
		fmt.Printf("    loaded %d companies in %v\n", loadedCount, time.Since(loadStarted).Round(time.Second))
		return nil
	})
	if err != nil {
		return err
	}
	if _, err := repo.companiesDB.ExecContext(ctx, "ANALYZE "+repo.companiesTable); err != nil {
		return fmt.Errorf("analyze %s: %w", repo.companiesTable, err)
	}
	return repo.RecreateCompanyYears(ctx, pastYears)
}

// setMapYears sets each company's MapYears.
func setMapYears(companies []Company, pastYears []CompanyYear) error {
	companyIndex := make(map[int32]int, len(companies))
	for i, company := range companies {
		companyIndex[company.CUI] = i
		companies[i].MapYears = 0
	}
	addYear := func(cui int32, year int16) error {
		if YearBit(year) == 0 {
			return fmt.Errorf("company %d: the years on the map run from %d to %d, not %d", cui, FirstMapYear, FirstMapYear+14, year)
		}
		companies[companyIndex[cui]].MapYears |= YearBit(year)
		return nil
	}
	for _, company := range companies {
		if err := addYear(company.CUI, company.FinancialYear); err != nil {
			return err
		}
	}
	for _, pastYear := range pastYears {
		if err := addYear(pastYear.CUI, pastYear.Year); err != nil {
			return err
		}
	}
	return nil
}

// copyRows bulk-loads rows into table with COPY, which database/sql does not offer: it runs
// on the pgx connection under connection, which also sees that connection's temporary tables.
func copyRows[T any](ctx context.Context, repo *Repository, connection *sql.Conn, table string, rows []T) (copiedCount int64, err error) {
	rowFields := columnFields[T](repo)
	columnNames := make([]string, len(rowFields))
	for i, columnField := range rowFields {
		columnNames[i] = columnField.Name
	}
	rowSource := pgx.CopyFromSlice(len(rows), func(i int) ([]any, error) { return columnValues(rowFields, &rows[i]), nil })
	err = connection.Raw(func(pgxConnection any) error {
		copiedCount, err = pgxConnection.(*stdlib.Conn).Conn().CopyFrom(ctx, pgx.Identifier(strings.Split(table, ".")), columnNames, rowSource)
		return err
	})
	return copiedCount, err
}

// withoutCompanyIndexes drops the secondary indexes, runs whileIndexesDropped and rebuilds
// them, also when it fails or the run is interrupted. It prints the statements that restore
// them should the process be killed. The index rows are scanned by sqlx without db tags, so
// the fields Schema, Name and Definition match the query's column aliases.
func (repo *Repository) withoutCompanyIndexes(ctx context.Context, whileIndexesDropped func() error) (err error) {
	var secondaryIndexes []struct{ Schema, Name, Definition string }
	err = repo.companiesDB.SelectContext(ctx, &secondaryIndexes, `
		SELECT n.nspname AS schema, i.relname AS name, pg_get_indexdef(i.oid) AS definition
		FROM pg_index x
		JOIN pg_class i ON i.oid = x.indexrelid
		JOIN pg_namespace n ON n.oid = i.relnamespace
		WHERE x.indrelid = $1::regclass
		  AND NOT EXISTS (SELECT 1 FROM pg_constraint c WHERE c.conindid = x.indexrelid)
		ORDER BY i.relname`, repo.companiesTable)
	if err != nil {
		return fmt.Errorf("list indexes: %w", err)
	}

	fmt.Printf("    dropping %d secondary indexes during the load; to restore them by hand:\n", len(secondaryIndexes))
	for _, index := range secondaryIndexes {
		fmt.Printf("      %s;\n", index.Definition)
	}
	defer func() {
		ctx := context.WithoutCancel(ctx)
		for _, index := range secondaryIndexes {
			rebuildStarted := time.Now()
			createStatement := strings.Replace(index.Definition, " INDEX ", " INDEX IF NOT EXISTS ", 1)
			if _, rebuildErr := repo.companiesDB.ExecContext(ctx, createStatement); rebuildErr != nil {
				err = errors.Join(err, fmt.Errorf("recreate index %s: %w", index.Name, rebuildErr))
				return
			}
			fmt.Printf("    rebuilt %s in %v\n", index.Name, time.Since(rebuildStarted).Round(time.Millisecond))
		}
	}()
	for _, index := range secondaryIndexes {
		if _, err := repo.companiesDB.ExecContext(ctx, "DROP INDEX IF EXISTS "+pgx.Identifier{index.Schema, index.Name}.Sanitize()); err != nil {
			return fmt.Errorf("drop index %s: %w", index.Name, err)
		}
	}
	return whileIndexesDropped()
}

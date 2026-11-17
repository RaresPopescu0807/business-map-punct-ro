package repository

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx/reflectx"
)

// public.companies is the table the map is built from. The import recreates it once
// a year (see RecreateCompanies); the snapshot reads it through
// private.company_filters (company_filters.go).

// Company is one companies row: the company from the register and its financial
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
	Street           string `db:"strada"`
	StreetNumber     string `db:"numar_strada"`
	Block            string `db:"bloc"`
	Staircase        string `db:"scara"`
	Floor            string `db:"etaj"`
	Apartment        string `db:"apartament"`
	PostalCode       string `db:"cod_postal"`
	Sector           int16  `db:"sector,null"`
	FullAddress      string `db:"adresa_completa"`
	FinancialYear    int16  `db:"an_financiar"`
	Turnover         int64  `db:"cifra_afaceri"`
	NetResult        int64  `db:"rezultat_net"`
	Employees        int32  `db:"numar_salariati"`
	Lat              int32  `db:"latitude"`          // micro-degrees, 0 when not placed
	Lon              int32  `db:"longitude"`         // micro-degrees, 0 when not placed
	GeocodePrecision int16  `db:"geocode_precision"` // 0 when not placed

	ANAFFlags      int16  `db:"anaf_flags"`             // the ANAF* bits below, 0 without ANAF
	ANAFCheckedOn  string `db:"anaf_verificat_la,null"` // YYYY-MM-DD
	FiscalDomicile string `db:"domiciliu_fiscal,null"`  // only when it is not the seat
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

	ANAFNotOperating = ANAFInactive | ANAFStruckOff | ANAFSuspended | ANAFWindingUp
)

// companyColumnFields are Company's fields, in order, as the sqlx mapper reads their tags.
func (repo *Repository) companyColumnFields() []*reflectx.FieldInfo {
	return repo.db.Mapper.TypeMap(reflect.TypeFor[Company]()).Tree.Children
}

// companyColumnValues returns company's values in the order of columnFields.
func companyColumnValues(columnFields []*reflectx.FieldInfo, company *Company) []any {
	companyStruct := reflect.ValueOf(company).Elem()
	columnValues := make([]any, len(columnFields))
	for i, columnField := range columnFields {
		fieldValue := companyStruct.FieldByIndex(columnField.Index)
		if _, nullable := columnField.Options["null"]; !nullable || !fieldValue.IsZero() {
			columnValues[i] = fieldValue.Interface()
		}
	}
	return columnValues
}

// RecreateCompanies empties the companies table and loads companies into it. The secondary
// indexes are dropped during the load and rebuilt after, which is faster than updating them
// row by row, and emptying the table frees its space at once: the database stays under the
// Supabase free tier's 500 MB. While it loads, the web app's search and company details,
// which read the table, find nothing; the map's filters read private.company_filters, which
// keeps the old companies until the snapshot refreshes it.
func (repo *Repository) RecreateCompanies(ctx context.Context, companies []Company) error {
	fmt.Printf("    database size before: %s\n", repo.databaseSize(ctx))
	err := repo.withoutCompanyIndexes(ctx, func() error {
		if _, err := repo.db.ExecContext(ctx, "TRUNCATE "+repo.companiesTable); err != nil {
			return fmt.Errorf("empty %s: %w", repo.companiesTable, err)
		}
		loadStarted := time.Now()
		loadedCount, err := repo.copyCompanies(ctx, companies)
		if err != nil {
			return fmt.Errorf("load companies: %w", err)
		}
		fmt.Printf("    loaded %d companies in %v\n", loadedCount, time.Since(loadStarted).Round(time.Second))
		return nil
	})
	if err != nil {
		return err
	}
	if _, err := repo.db.ExecContext(ctx, "ANALYZE "+repo.companiesTable); err != nil {
		return fmt.Errorf("analyze %s: %w", repo.companiesTable, err)
	}
	fmt.Printf("    database size after: %s\n", repo.databaseSize(ctx))
	return nil
}

// copyCompanies bulk-loads companies with COPY, which database/sql does not offer: it runs
// on the pgx connection under one of the pool's connections.
func (repo *Repository) copyCompanies(ctx context.Context, companies []Company) (copiedCount int64, err error) {
	columnFields := repo.companyColumnFields()
	columnNames := make([]string, len(columnFields))
	for i, columnField := range columnFields {
		columnNames[i] = columnField.Name
	}
	companyRows := pgx.CopyFromSlice(len(companies), func(i int) ([]any, error) { return companyColumnValues(columnFields, &companies[i]), nil })
	pooledConnection, err := repo.db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer pooledConnection.Close()
	err = pooledConnection.Raw(func(pgxConnection any) error {
		copiedCount, err = pgxConnection.(*stdlib.Conn).Conn().CopyFrom(ctx, pgx.Identifier(strings.Split(repo.companiesTable, ".")), columnNames, companyRows)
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
	err = repo.db.SelectContext(ctx, &secondaryIndexes, `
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
			if _, rebuildErr := repo.db.ExecContext(ctx, createStatement); rebuildErr != nil {
				err = errors.Join(err, fmt.Errorf("recreate index %s: %w", index.Name, rebuildErr))
				return
			}
			fmt.Printf("    rebuilt %s in %v\n", index.Name, time.Since(rebuildStarted).Round(time.Millisecond))
		}
	}()
	for _, index := range secondaryIndexes {
		if _, err := repo.db.ExecContext(ctx, "DROP INDEX IF EXISTS "+pgx.Identifier{index.Schema, index.Name}.Sanitize()); err != nil {
			return fmt.Errorf("drop index %s: %w", index.Name, err)
		}
	}
	return whileIndexesDropped()
}

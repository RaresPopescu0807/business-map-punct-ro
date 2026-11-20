// Package sources reads the public sources. This package is step 1 of the import: it joins
// the two sources about the companies into the companies to store,
//
//   - the ONRC trade register (od_firme.csv, onrc.go): identity, legal form, registered
//     address, and its yearly dumps for the address and state in past years;
//   - the ANAF financial statements (anaf.go): activity code, turnover, net result,
//     employees.
//
// Only companies that filed a statement for one of the years the map shows are kept.
// tax_payers/ asks ANAF's taxpayer service about them (step 2), and osm/ reads the
// OpenStreetMap extract the map is built from (step 3).
package sources

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// ReadCompanies joins the register with the financial statements of each year from
// firstYear to the most recent (firstYear 0: only the most recent). companies, ordered by
// CUI, are the companies in the register that filed for any of these years, each with its
// latest statement. pastYears are the years before the most recent: a row for each company
// and year it filed, with its address and state from the register's dump of that year, in
// dumpsDirectory/<year>; none when dumpsDirectory is "".
func ReadCompanies(onrcPath, statementsDir, dumpsDirectory string, firstYear int16) (companies []repository.Company, pastYears []repository.CompanyYear, err error) {
	statementsByYear, err := readFinancialStatements(statementsDir, firstYear)
	if err != nil {
		return nil, nil, fmt.Errorf("read financial statements: %w", err)
	}
	years := slices.Sorted(maps.Keys(statementsByYear))
	for _, year := range years {
		fmt.Printf("    %d financial statements for %d (%s)\n", len(statementsByYear[year]), year, statementsDir)
	}
	// latestStatement returns the company's statement of the latest year it filed for.
	latestStatement := func(cui int32) (financialStatement, int16, bool) {
		for _, year := range slices.Backward(years) {
			if statement, filed := statementsByYear[year][cui]; filed {
				return statement, year, true
			}
		}
		return financialStatement{}, 0, false
	}

	registrations, registerStats, err := readONRC(onrcPath, func(cui int32) bool { _, _, filed := latestStatement(cui); return filed })
	if err != nil {
		return nil, nil, fmt.Errorf("read ONRC register: %w", err)
	}
	fmt.Printf("    %d ONRC rows: %d without CUI, %d malformed, %d repeated registrations (%d at another address, newest kept)\n",
		registerStats.DataRows, registerStats.RowsWithoutCUI, registerStats.MalformedRows, registerStats.RepeatedRegistrations, registerStats.MovedRegistrations)
	fmt.Printf("    %d companies with a statement and a registration\n", len(registrations))

	companies = make([]repository.Company, 0, len(registrations))
	for cui, registration := range registrations {
		statement, year, _ := latestStatement(cui)
		companies = append(companies, newCompany(registration, statement, year))
	}
	slices.SortFunc(companies, func(firstCompany, secondCompany repository.Company) int {
		return cmp.Compare(firstCompany.CUI, secondCompany.CUI)
	})

	if dumpsDirectory == "" {
		return companies, nil, nil
	}
	for _, year := range years[:len(years)-1] {
		statements := statementsByYear[year]
		dumpDirectory := filepath.Join(dumpsDirectory, strconv.Itoa(int(year)))
		yearRegistrations, _, err := readONRCDump(dumpDirectory, func(cui int32) bool {
			_, filed := statements[cui]
			_, registered := registrations[cui]
			return filed && registered
		})
		if err != nil {
			return nil, nil, fmt.Errorf("read ONRC dump of %d: %w", year, err)
		}
		yearCompanies, missingFromDump := 0, 0
		for cui, statement := range statements {
			today, registered := registrations[cui]
			if !registered {
				continue
			}
			// A company the dump lacks keeps today's address, without a state.
			yearRegistration, inDump := yearRegistrations[cui]
			if !inDump {
				yearRegistration = today
				missingFromDump++
			}
			pastYears = append(pastYears, newCompanyYear(today, yearRegistration, statement, year))
			yearCompanies++
		}
		fmt.Printf("    %d: %d companies, %d of them not in the dump of %s (today's address kept)\n", year, yearCompanies, missingFromDump, dumpDirectory)
	}
	return companies, pastYears, nil
}

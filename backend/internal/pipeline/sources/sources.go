// Package sources reads the public sources. This package is step 1 of the import: it joins
// the two sources about the companies into the companies to store,
//
//   - the ONRC trade register (od_firme.csv, onrc.go): identity, legal form, registered
//     address;
//   - the ANAF financial statements (anaf.go): activity code, turnover, net result,
//     employees.
//
// Only companies that filed a statement for the most recent year are kept. tax_payers/ asks
// ANAF's taxpayer service about them (step 2), and osm/ reads the OpenStreetMap extract the
// map is built from (step 3).
package sources

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// ReadCompanies joins the register with the financial statements into the companies to store,
// ordered by CUI.
func ReadCompanies(onrcPath, statementsDir string) ([]repository.Company, error) {
	statements, year, err := readFinancialStatements(statementsDir)
	if err != nil {
		return nil, fmt.Errorf("read financial statements: %w", err)
	}
	fmt.Printf("    %d financial statements for %d (%s)\n", len(statements), year, statementsDir)

	registrations, registerStats, err := readONRC(onrcPath, func(cui int32) bool { _, ok := statements[cui]; return ok })
	if err != nil {
		return nil, fmt.Errorf("read ONRC register: %w", err)
	}
	fmt.Printf("    %d ONRC rows: %d without CUI, %d malformed, %d repeated registrations (%d at another address, newest kept)\n",
		registerStats.DataRows, registerStats.RowsWithoutCUI, registerStats.MalformedRows, registerStats.RepeatedRegistrations, registerStats.MovedRegistrations)
	fmt.Printf("    %d companies with a statement and a registration (%d statements without a registration skipped)\n",
		len(registrations), len(statements)-len(registrations))

	companies := make([]repository.Company, 0, len(registrations))
	for cui, registration := range registrations {
		companies = append(companies, newCompany(registration, statements[cui], year))
	}
	slices.SortFunc(companies, func(firstCompany, secondCompany repository.Company) int {
		return cmp.Compare(firstCompany.CUI, secondCompany.CUI)
	})
	return companies, nil
}

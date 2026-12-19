package sources

import (
	"strings"
	"unique"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// newCompany joins a registration with the company's financial statement for year; the
// geocoder adds its place on the map. The sector is the one the geocoder reads from the
// address, which the register gives in the locality ("Bucureşti Sectorul 2") more often
// than in its sector field.
func newCompany(registration onrcRegistration, statement financialStatement, year int16) repository.Company {
	return repository.Company{
		CUI:              registration.CUI,
		Name:             registration.Name,
		RegistrationCode: registration.RegistrationCode,
		RegisteredOn:     registration.RegisteredOn,
		LegalForm:        registration.LegalForm,
		CAEN:             statement.CAEN,
		County:           registration.County,
		Locality:         registration.Locality,
		Street:           registration.Street,
		StreetNumber:     registration.StreetNumber,
		Block:            registration.Block,
		PostalCode:       registration.PostalCode,
		Sector:           int16(address.ParseLocality(registration.County, registration.Locality, int(registration.Sector)).Sector),
		FullAddress:      formatAddress(registration),
		FinancialYear:    year,
		Turnover:         statement.Turnover,
		NetResult:        statement.NetProfit - statement.NetLoss,
		Employees:        statement.Employees,
		FixedAssets:      statement.FixedAssets,
		CurrentAssets:    statement.CurrentAssets,
		Debts:            statement.Debts,
		Equity:           statement.Equity,
		Revenue:          statement.Revenue,
		Expenses:         statement.Expenses,
	}
}

// newCompanyYear is a company in a past year: that year's statement, and its name, address
// and state in the register at the end of the year (registration), which the geocoder places.
// An address the dump writes as today's register does (today) takes today's strings, and
// any other a copy, so that the dump's rows are not kept in memory with it, and is
// formatted for display. The name is kept only when it is another than today's (sameName).
func newCompanyYear(today, registration onrcRegistration, statement financialStatement, year int16) repository.CompanyYear {
	var name, fullAddress string
	if !sameName(today.Name, registration.Name) {
		name = strings.Clone(registration.Name)
	}
	if sameAddress(today, registration) {
		registration.County, registration.Locality, registration.Street = today.County, today.Locality, today.Street
		registration.StreetNumber, registration.Block, registration.PostalCode = today.StreetNumber, today.Block, today.PostalCode
	} else {
		fullAddress = formatAddress(registration)
		registration.County, registration.Locality, registration.Street = strings.Clone(registration.County), strings.Clone(registration.Locality), strings.Clone(registration.Street)
		registration.StreetNumber, registration.Block, registration.PostalCode = strings.Clone(registration.StreetNumber), strings.Clone(registration.Block), strings.Clone(registration.PostalCode)
	}
	flags := registration.Flags
	if statement.Equity < 0 {
		flags |= repository.NegativeEquity
	}
	return repository.CompanyYear{
		CUI:          registration.CUI,
		Year:         year,
		Turnover:     statement.Turnover,
		NetResult:    statement.NetProfit - statement.NetLoss,
		Employees:    statement.Employees,
		Debts:        statement.Debts,
		Flags:        flags,
		CAEN:         unique.Make(statement.CAEN).Value(), // a few hundred codes, shared
		Name:         name,
		FullAddress:  fullAddress,
		County:       registration.County,
		Locality:     registration.Locality,
		Sector:       int16(address.ParseLocality(registration.County, registration.Locality, int(registration.Sector)).Sector),
		Street:       registration.Street,
		StreetNumber: registration.StreetNumber,
		Block:        registration.Block,
		PostalCode:   registration.PostalCode,
	}
}

func sameAddress(first, second onrcRegistration) bool {
	return first.County == second.County && first.Locality == second.Locality && first.Street == second.Street &&
		first.StreetNumber == second.StreetNumber && first.Block == second.Block && first.PostalCode == second.PostalCode
}

// formatAddress renders the display address, e.g.
// "Str. FLORILOR, Nr. 12, Bl. A2, Sc. B, Ap. 10, Sat Floreşti, Comuna Floreşti, Jud. Cluj".
// The county is omitted for Bucharest, whose locality already names it. A character the
// register cut in half ("mansard\xc4" in the 2022 and 2023 dumps) is dropped: Postgres stores
// only valid UTF-8.
func formatAddress(registration onrcRegistration) string {
	addressParts := make([]string, 0, 7)
	addPart := func(prefix, partText string) {
		if partText != "" {
			addressParts = append(addressParts, prefix+partText)
		}
	}
	addPart("", registration.Street)
	addPart("Nr. ", registration.StreetNumber)
	addPart("Bl. ", registration.Block)
	addPart("Sc. ", registration.Staircase)
	addPart("Ap. ", registration.Apartment)
	addPart("", registration.Locality)
	if address.Clean(registration.County) != "bucuresti" {
		addPart("Jud. ", registration.County)
	}
	return strings.ToValidUTF8(strings.Join(addressParts, ", "), "")
}

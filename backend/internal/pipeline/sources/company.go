package sources

import (
	"strings"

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
		Staircase:        registration.Staircase,
		Floor:            registration.Floor,
		Apartment:        registration.Apartment,
		PostalCode:       registration.PostalCode,
		Sector:           int16(address.ParseLocality(registration.County, registration.Locality, int(registration.Sector)).Sector),
		FullAddress:      formatAddress(registration),
		FinancialYear:    year,
		Turnover:         statement.Turnover,
		NetResult:        statement.NetProfit - statement.NetLoss,
		Employees:        statement.Employees,
	}
}

// formatAddress renders the display address, e.g.
// "Str. FLORILOR, Nr. 12, Bl. A2, Sc. B, Ap. 10, Sat Floreşti, Comuna Floreşti, Jud. Cluj".
// The county is omitted for Bucharest, whose locality already names it.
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
	return strings.Join(addressParts, ", ")
}

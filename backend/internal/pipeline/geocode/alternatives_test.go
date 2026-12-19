package geocode

import (
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/sources/tax_payers"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

func anafAddress(county, locality, street, number string) *address.Address {
	parsed := address.ParseANAF(county, locality, street, number, "")
	return &parsed
}

func TestAlternatives(t *testing.T) {
	// The register places it at the centre of Cluj-Napoca: no such street.
	placedAtTheCentre := repository.Company{CUI: 1, County: "Cluj", Locality: "Municipiul Cluj-Napoca", Street: "Str. INEXISTENTA", StreetNumber: "1"}
	// The register could not name its locality, nor can its street tell it.
	unresolved := repository.Company{CUI: 2, County: "Cluj", Locality: "***localitatea negasita***", Street: "Str. INEXISTENTA"}
	houseInCluj := anafAddress("CLUJ", "Mun. Cluj-Napoca", "Str. Avram Iancu", "5")
	noSuchStreet := anafAddress("CLUJ", "Mun. Cluj-Napoca", "Str. Inexistenta", "2")
	streetInCluj := anafAddress("CLUJ", "Mun. Cluj-Napoca", "Str. Mihai Bravu", "")

	tests := []struct {
		name       string
		company    repository.Company
		anaf       tax_payers.Addresses
		wantRule   string
		wantSource Source
	}{
		{"an alternative placed better wins", placedAtTheCentre, tax_payers.Addresses{Seat: houseInCluj}, "anaf_seat.house", ANAFSeat},
		{"an alternative placed no better loses", placedAtTheCentre, tax_payers.Addresses{Seat: noSuchStreet}, "locality.centre", Register},
		{"an alternative in another UAT loses", placedAtTheCentre,
			tax_payers.Addresses{Seat: anafAddress("CLUJ", "Sat Floreşti Com. Floreşti", "Str. Principală", "")}, "locality.centre", Register},
		{"a company placed well is not tried",
			repository.Company{CUI: 3, County: "Cluj", Locality: "Municipiul Cluj-Napoca", Street: "Str. MIHAI BRAVU"},
			tax_payers.Addresses{Seat: houseInCluj}, "street", Register},
		{"unresolved, an alternative in its county wins", unresolved, tax_payers.Addresses{Seat: houseInCluj}, "anaf_seat.house", ANAFSeat},
		{"unresolved, an alternative in another county loses", unresolved,
			tax_payers.Addresses{Seat: anafAddress("MUNICIPIUL BUCUREŞTI", "Sector 2 Mun. Bucureşti", "Şos. de Centură", "")}, "unresolved.locality_missing", Register},
		{"the domicile wins over a seat placed worse", placedAtTheCentre,
			tax_payers.Addresses{Seat: streetInCluj, FiscalDomicile: houseInCluj}, "fiscal_domicile.house", FiscalDomicile},
		{"the domicile loses to a seat placed as well", placedAtTheCentre,
			tax_payers.Addresses{Seat: houseInCluj, FiscalDomicile: houseInCluj}, "anaf_seat.house", ANAFSeat},
		{"the domicile, when the seat places nothing better", placedAtTheCentre,
			tax_payers.Addresses{Seat: noSuchStreet, FiscalDomicile: streetInCluj}, "fiscal_domicile.street", FiscalDomicile},
	}
	resolver := testResolver()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			companies := []repository.Company{tt.company}
			companies[0].ANAFFlags = repository.ANAFFound
			companies[0].FullAddress, companies[0].FiscalDomicile = "the seat", "the fiscal domicile"
			companyOutcomes, _ := resolveCompanies(resolver, companies, []tax_payers.Addresses{tt.anaf})
			got := companyOutcomes[0]
			if got.placement.RuleName != tt.wantRule || got.source != tt.wantSource {
				t.Fatalf("rule %q from %v (%s), want %q from %v", got.placement.RuleName, got.source, got.placement.Detail, tt.wantRule, tt.wantSource)
			}
			if company := companies[0]; company.GeocodePrecision != int16(got.placement.Precision) ||
				(company.ANAFFlags&repository.ANAFPlacedAtFiscalDomicile != 0) != (tt.wantSource == FiscalDomicile) ||
				company.ANAFFlags&repository.ANAFFound == 0 ||
				(company.FullAddress == "the fiscal domicile") != (tt.wantSource == FiscalDomicile) {
				t.Errorf("company %+v", company)
			}
		})
	}
}

package geocode

import (
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// TestLocateYearsKeepsMovedAddresses keeps a past year's address only when it is another
// place than today's.
func TestLocateYearsKeepsMovedAddresses(t *testing.T) {
	companies := []repository.Company{{
		CUI: 1, County: "Cluj", Locality: "Municipiul Cluj-Napoca", Street: "Str. AVRAM IANCU", StreetNumber: "3",
		FullAddress: "Str. AVRAM IANCU, Nr. 3, Municipiul Cluj-Napoca, Jud. Cluj", Lat: 46770200, Lon: 23582000,
	}}
	pastYears := []repository.CompanyYear{
		// The same place, written as an older dump does.
		{CUI: 1, Year: 2022, County: "Cluj", Locality: "Mun. Cluj-Napoca", Street: "Strada Avram Iancu", StreetNumber: "3",
			FullAddress: "Strada Avram Iancu, Nr. 3, Mun. Cluj-Napoca, Jud. Cluj"},
		// Another house on the street.
		{CUI: 1, Year: 2023, County: "Cluj", Locality: "Municipiul Cluj-Napoca", Street: "Str. AVRAM IANCU", StreetNumber: "9",
			FullAddress: "Str. AVRAM IANCU, Nr. 9, Municipiul Cluj-Napoca, Jud. Cluj"},
	}
	LocateYears(testMap(), companies, pastYears)
	if pastYears[0].FullAddress != "" || pastYears[0].Lat != companies[0].Lat {
		t.Errorf("the same place keeps its address or moves: %+v", pastYears[0])
	}
	if pastYears[1].FullAddress == "" {
		t.Errorf("another house lost its address: %+v", pastYears[1])
	}
}

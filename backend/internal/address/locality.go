package address

import (
	"fmt"
	"strconv"
	"strings"
)

// UATKind is the kind of administrative-territorial unit (UAT): the level of communes,
// towns and cities that OpenStreetMap maps as admin_level=8 boundaries.
type UATKind int

const (
	UnknownKind UATKind = iota
	Municipiu           // city
	Oras                // town
	Comuna              // rural commune made of villages
)

// Locality is where a register address says the company is.
type Locality struct {
	CountyKey string // normalized county name, e.g. "bistrita nasaud", "bucuresti"
	// UATKey is the normalized commune/town/city name, "bucuresti" for Bucharest; "" when
	// the register gives a single name without saying what it is.
	UATKey  string
	UATKind UATKind
	// settlementKey is the normalized village, town quarter or Bucharest sector ("Sat X",
	// "Loc. X", "Sectorul 2"), or the single undesignated name when UATKey is "".
	settlementKey string
	// Sector is the Bucharest sector the address is in, 1-6, 0 when it names none.
	Sector int
}

var localityPartDesignations = newSynonyms(map[string][]string{
	"settlement": {"sat", "satul", "loc", "localitatea"},
	"comuna":     {"comuna", "com"},
	"oras":       {"oras", "orasul", "ors"}, // "Orş." is ANAF's
	"municipiu":  {"municipiul", "mun"},
})

// ParseLocality reads the ADR_JUDET / ADR_LOCALITATE / ADR_SECTOR fields of the register:
//
//	"Sat Floreşti, Comuna Floreşti"  -> UAT "floresti" (comuna), settlement "floresti"
//	"Loc. Băiţa, Oraş Nucet"         -> UAT "nucet" (oras), settlement "baita"
//	"Municipiul Cluj-Napoca"         -> UAT "cluj napoca" (municipiu)
//	"Bucureşti Sectorul 2"           -> UAT "bucuresti" (municipiu), settlement "sector 2"
//	"Craiova"                        -> settlement "craiova", resolved later
func ParseLocality(rawCounty, rawLocality string, sector int) Locality {
	locality := Locality{CountyKey: NormalizeName(rawCounty)}
	if locality.CountyKey == "bucuresti" {
		// The register writes Bucharest addresses as "Bucureşti Sectorul N", and sometimes
		// gives the sector only in ADR_SECTOR. The sectors are Bucharest's settlements.
		locality.UATKey, locality.UATKind = "bucuresti", Municipiu
		sectorNumber := bucharestSector(Clean(rawLocality))
		if sectorNumber == 0 && isSector(sector) {
			sectorNumber = sector
		}
		if sectorNumber > 0 {
			locality.Sector = sectorNumber
			locality.settlementKey = NormalizeName(fmt.Sprintf("Sectorul %d", sectorNumber))
		}
		return locality
	}
	if strings.Contains(Clean(rawLocality), "localitatea negasita") {
		return locality // the register could not place the address either
	}

	for _, localityPart := range strings.Split(rawLocality, ",") {
		partTokens := strings.Fields(Clean(localityPart))
		partNameTokens, designation, _ := localityPartDesignations.cutPrefix(partTokens)
		nameKey := NormalizeName(strings.Join(partNameTokens, " "))
		if nameKey == "" {
			continue
		}
		switch designation {
		case "comuna":
			locality.UATKey, locality.UATKind = nameKey, Comuna
		case "oras":
			locality.UATKey, locality.UATKind = nameKey, Oras
		case "municipiu":
			locality.UATKey, locality.UATKind = nameKey, Municipiu
		default:
			if locality.settlementKey == "" {
				locality.settlementKey = nameKey
			}
		}
	}
	return locality
}

// bucharestSector reads "bucuresti sectorul 2" or "sector 2".
func bucharestSector(cleanedLocality string) int {
	localityTokens := strings.Fields(cleanedLocality)
	for i, localityToken := range localityTokens {
		if (localityToken == "sector" || localityToken == "sectorul") && i+1 < len(localityTokens) {
			if sector, err := strconv.Atoi(localityTokens[i+1]); err == nil && isSector(sector) {
				return sector
			}
		}
	}
	return 0
}

// isSector reports whether sector is one of Bucharest's six sectors.
func isSector(sector int) bool { return sector >= 1 && sector <= 6 }

package address

import (
	"slices"
	"strings"
)

// ParseANAF parses an address from ANAF's taxpayer service. ANAF uses the register's words,
// but writes Bucharest's county as "MUNICIPIUL BUCUREŞTI" and puts no commas between the
// parts of a locality ("Sat Budeasa Mare Com. Budeasa").
func ParseANAF(county, locality, street, number, block string) Address {
	countyWords, _, _ := localityPartDesignations.cutPrefix(strings.Fields(Clean(county)))
	return Parse(strings.Join(countyWords, " "), withCommasBetweenParts(locality), street, number, block, 0)
}

// withCommasBetweenParts turns "Sat Cerna Sat Com. Padeş" into "Sat Cerna Sat, Com. Padeş":
// a designation followed by another one, or by nothing, is part of a name.
func withCommasBetweenParts(locality string) string {
	words := strings.Fields(locality)
	isDesignation := func(i int) bool {
		_, ok := localityPartDesignations[Clean(words[i])]
		return ok
	}
	for i := 1; i < len(words)-1; i++ {
		if isDesignation(i) && !isDesignation(i+1) {
			words[i-1] += ","
		}
	}
	return strings.Join(words, " ")
}

// DomicileBlock returns the block of ANAF's one-line address: " BL.16" of
// "JUD. SĂLAJ, MUN. ZALĂU, BLD. MIHAI VITEAZUL, NR.34, BL.16, AP.6".
func DomicileBlock(addressLine string) string {
	for _, part := range strings.Split(addressLine, ",") {
		if BlockName(part) != "" {
			return part
		}
	}
	return ""
}

// SamePlace reports whether two addresses are the same place. ANAF often writes a company's
// seat and fiscal domicile as one address spelled two ways (Stîngă and Stângă, Calea Lugoj
// and Calea Lugojului, M. Eminescu and Mihail Eminescu), and a part only one of them gives
// is no difference.
func SamePlace(first, second Address) bool {
	if first.Locality.CountyKey != second.Locality.CountyKey || first.Locality.UATKey != second.Locality.UATKey ||
		!sameOrMissing(first.SettlementKey(), second.SettlementKey()) || !sameOrMissing(first.Number.Key, second.Number.Key) {
		return false
	}
	firstStreets, secondStreets := namedStreets(first), namedStreets(second)
	if len(firstStreets) == 0 || len(secondStreets) == 0 {
		return true
	}
	for _, firstStreet := range firstStreets {
		for _, secondStreet := range secondStreets {
			if sameStreetName(firstStreet, secondStreet) {
				return true
			}
		}
	}
	return false
}

func sameOrMissing(first, second string) bool {
	return first == "" || second == "" || first == second
}

// namedStreets returns the street and the parts of a longer street field ("Str. Spiru
// Haret, Pavilion Adm"), without a street named like the village or the UAT.
func namedStreets(address Address) []Street {
	placeNames := []string{Fold(address.SettlementKey()), Fold(address.Locality.UATKey)}
	var streets []Street
	for _, street := range append([]Street{address.Street}, address.StreetParts...) {
		if street.NameKey != "" && !slices.Contains(placeNames, Fold(street.NameKey)) {
			streets = append(streets, street)
		}
	}
	return streets
}

func sameStreetName(first, second Street) bool {
	if first.NameKey == second.NameKey || SameWords(first.NameWords, second.NameWords) ||
		InitialsMatch(first.NameWords, second.NameWords) || InitialsMatch(second.NameWords, first.NameWords) {
		return true
	}
	firstSpellings := spellings(first.NameKey)
	for spelling := range spellings(second.NameKey) {
		if firstSpellings[spelling] {
			return true
		}
	}
	return false
}

// spellings returns nameKey and the other ways it is written (see compare.go), each with
// its words folded and sorted.
func spellings(nameKey string) map[string]bool {
	variants := slices.Concat([]string{nameKey}, Nominative(nameKey), EForI(nameKey), DropLastLetter(nameKey),
		WithoutGlideI(nameKey), WithoutConnectives(nameKey))
	result := map[string]bool{}
	for _, variant := range variants {
		words := strings.Fields(variant)
		for i, word := range words {
			words[i] = foldWord(word)
		}
		slices.Sort(words)
		result[strings.Join(words, " ")] = true
	}
	return result
}

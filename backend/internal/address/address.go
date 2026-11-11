package address

import (
	"regexp"
	"strings"
)

// Address is a register address split into the parts the geocoder matches on.
type Address struct {
	Locality Locality
	Street   Street
	Number   Number
	BlockKey string // apartment block key, see ParseBlock
	Postcode string // six-digit postal code, see ParsePostcode; "" when unknown
	// StreetParts are the parts of a street field that holds more than a street, each
	// parsed as a street ("Calea Aradului, DN 69 km 6", "Vasile Alecsandri si Constantin
	// Daniel"); nil when it holds one (see splitStreetField).
	StreetParts []Street
}

// SettlementKey is the key of the settlement the register names: in the locality field,
// or in the street field ("Sat Lunca"); "" when it names none.
func (address Address) SettlementKey() string {
	if address.Locality.settlementKey != "" {
		return address.Locality.settlementKey
	}
	return address.Street.villageKey
}

// numberInStreet finds a house number the register left in the street field
// ("Str. Florilor nr. 12"). Only an explicit "nr" counts: without it the trailing number
// usually belongs to the name ("1 Decembrie 1918").
var numberInStreet = regexp.MustCompile(`(?i)^(.*?)[\s,]+nr\.?\s*(\d.*)$`)

func Parse(rawCounty, rawLocality, rawStreet, rawNumber, rawBlock string, sector int) Address {
	if strings.TrimSpace(rawNumber) == "" {
		if streetAndNumber := numberInStreet.FindStringSubmatch(rawStreet); streetAndNumber != nil {
			rawStreet, rawNumber = streetAndNumber[1], streetAndNumber[2]
		}
	}
	parsed := Address{
		Locality: ParseLocality(rawCounty, rawLocality, sector),
		Street:   ParseStreet(rawStreet),
		Number:   ParseNumber(rawNumber),
		BlockKey: ParseBlock(rawBlock),
	}
	if parsed.Number.Key == "" {
		parsed.Number.Kilometres = parseKilometres(rawNumber + " " + rawStreet)
	}
	if rawParts := splitStreetField(rawStreet); len(rawParts) > 1 {
		for _, rawPart := range rawParts {
			parsed.StreetParts = append(parsed.StreetParts, ParseStreet(rawPart))
		}
	}
	return parsed
}

// streetFieldSeparators split a street field that holds more than a street: notes after a
// comma, parenthesis or dash ("Str. Spiru Haret, Pavilion Adm"), or a corner ("Vasile
// Alecsandri si Constantin Daniel"). roadMarkers start a part of their own: a road or
// kilometre written after a street ("Calea Torontalului DN 6").
var (
	streetFieldSeparators = regexp.MustCompile(`(?i)\s*[,;(]\s*|\s+-\s+|\s+(si|și|şi|colt cu|colț cu|colţ cu)\s+`)
	roadMarkers           = regexp.MustCompile(`(?i)\s(dn|dj|km)\b`)
)

// splitStreetField splits a street field at streetFieldSeparators and before roadMarkers.
func splitStreetField(rawStreet string) []string {
	var rawParts []string
	for _, rawPart := range streetFieldSeparators.Split(roadMarkers.ReplaceAllString(rawStreet, ",${1}"), -1) {
		if rawPart = strings.TrimSpace(strings.Trim(rawPart, ")")); rawPart != "" {
			rawParts = append(rawParts, rawPart)
		}
	}
	return rawParts
}

// ParsePostcode returns a six-digit postal code, or "" for anything else: the register still
// holds many codes of the system replaced in 2003 (four or five digits, one for a whole town
// or district), which cannot tell streets apart.
func ParsePostcode(rawPostcode string) string {
	postcode := strings.TrimSpace(rawPostcode)
	if len(postcode) != 6 || !isDigits(postcode) {
		return ""
	}
	return postcode
}

// blockLabels are the words written in front of a block's name: "Bl. 14", "Bloc A2".
var blockLabels = map[string]bool{"bl": true, "bloc": true, "blocul": true}

// blockStopWords start the part of a block designation after the block's name: its
// staircase, flat or floor ("Bl. 14 Sc. B").
var blockStopWords = map[string]bool{"sc": true, "scara": true, "ap": true, "et": true, "etaj": true, "nr": true}

// ParseBlock normalizes an apartment block designation to a key: "M 25" -> "m25",
// "Bl. 14 Sc. B" -> "14", "Bloc A2" -> "a2". Returns "" for empty or placeholder values.
func ParseBlock(rawBlock string) string {
	blockTokens := strings.Fields(Clean(rawBlock))
	if len(blockTokens) > 0 && blockLabels[blockTokens[0]] {
		blockTokens = blockTokens[1:]
	}
	return blockKeyOf(blockTokens)
}

// blockKeyOf joins the words of a block's name, up to the first stop word (see
// blockStopWords): "m 25 sc b" -> "m25". Returns "" for the placeholder "0".
func blockKeyOf(blockTokens []string) string {
	var keyBuilder strings.Builder
	for _, blockToken := range blockTokens {
		if blockStopWords[blockToken] {
			break
		}
		keyBuilder.WriteString(blockToken)
	}
	if blockKey := keyBuilder.String(); blockKey != "0" {
		return blockKey
	}
	return ""
}

// blockShapedNumber is a house number shaped like a block's name: one or two letters,
// then digits (F2, A140, D16). House numbers start with their digits (12, 12A).
var blockShapedNumber = regexp.MustCompile(`^([a-z]{1,2})[0-9]+[a-z]?$`)

// HouseNumberBlock returns the block an OSM house number designates: "Bl. F2", or a block's
// name alone, which mappers put there too (Mangalia's blocks on 1 Decembrie 1918: F2, B1,
// A140); "" for a house number. A kilometre or number marker (KM12, NR5) is no block.
func HouseNumberBlock(houseNumber string) string {
	if blockKey := BlockName(houseNumber); blockKey != "" {
		return blockKey
	}
	joinedNumber := strings.Join(strings.Fields(Clean(houseNumber)), "")
	if blockSubmatch := blockShapedNumber.FindStringSubmatch(joinedNumber); blockSubmatch != nil && blockSubmatch[1] != "km" && blockSubmatch[1] != "nr" {
		return joinedNumber
	}
	return ""
}

// BlockName extracts the block key from an OSM building name or housename such as
// "Bloc A2" or "Bl. 14 Sc. B"; it returns "" when the name does not designate a block.
func BlockName(buildingName string) string {
	buildingTokens := strings.Fields(Clean(buildingName))
	if len(buildingTokens) < 2 || !blockLabels[buildingTokens[0]] {
		return ""
	}
	return blockKeyOf(buildingTokens[1:])
}

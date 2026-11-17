package address

import (
	"regexp"
	"slices"
	"strings"
)

type StreetKind int

const (
	NoStreet    StreetKind = iota // empty, or a village/commune name instead of a street
	NamedStreet                   // a street, avenue, square, ..., or a road by its number ("DN 69")
	NamedArea                     // a district, industrial zone, resort, ...
)

// Street is a normalized street designation.
type Street struct {
	Kind StreetKind
	// Type is the canonical street type ("strada", "bulevard", ...), "" when not written.
	Type string
	// NameKey is the street or area name without type, titles and spelling noise; it is the
	// key streets are matched on. NameWords is NameKey split into words.
	NameKey   string
	NameWords []string
	// Titled is set when a rank or profession comes before the name ("Strada General
	// Mociulschi"): such names often leave out the person's first names.
	Titled bool
	// UnnotedKey is the name without its notes in parentheses, when it has any (see notePattern):
	// "pelbartus" for PELBARTUS (DE TIMISOARA).
	UnnotedKey string
	// villageKey is set when the street field names a village ("Sat Lunca") instead of a
	// street; the register sometimes puts the village there instead of in the locality.
	villageKey string
}

// streetTypes maps each canonical type to its spellings (cleaned). "Drumul" is a type like
// "Strada" (NISIPOASA is Drumul Nisipoasa); in "Bulevardul Drumul Taberei" it is the second
// type, which wins, on both sides alike. "Al." is not a type: in the register it
// abbreviates "Alexandru" ("Al. I. Cuza"), not "Aleea".
var streetTypes = newSynonyms(map[string][]string{
	"strada":      {"strada", "str"},
	"bulevard":    {"bulevardul", "bulevard", "bd", "bdul", "b dul", "blvd", "bld"},
	"calea":       {"calea", "cal"},
	"drum":        {"drumul", "drum", "drm"},
	"strapungere": {"strapungerea", "strapungere"},
	"sosea":       {"soseaua", "sosea", "sos"},
	"alee":        {"aleea", "alee", "ale"},
	"intrare":     {"intrarea", "intrare", "intr", "int"},
	"piata":       {"piata", "p ta", "pta"},
	"piateta":     {"piateta"},
	"splai":       {"splaiul", "splai", "spl"},
	"prelungire":  {"prelungirea", "prelungire", "prel", "prl"}, // PRL. GHENCEA
	"fundatura":   {"fundatura", "fundac", "fundacul", "fund", "fdt", "f dt", "fnd", "fdc"},
	"stradela":    {"stradela", "str la", "s dela", "sdla", "std"},
	"pasaj":       {"pasajul", "pasaj"},
})

// trailingStreetTypes are the types written after the name (cleaned), with the type each
// stands for: Hungarian names end with theirs, which OSM tags in Hungarian-speaking towns
// (name:hu) and the register sometimes uses (RÉT for Strada Poienii, Rét utca); the
// register also writes some Romanian types last (SILVESTRU STRĂPUNGERE for Străpungerea
// Silvestru).
var trailingStreetTypes = map[string]string{
	"utca": "strada", "ut": "calea", "korut": "bulevard", "ter": "piata", "koz": "intrare", "setany": "alee",
	"strapungere": "strapungere", "strapungerea": "strapungere",
}

// IsSecondaryType reports whether streets of type streetType are the small streets and squares
// usually named after a main street of the same name (Intrarea Florilor next to Strada
// Florilor).
func IsSecondaryType(streetType string) bool {
	switch streetType {
	case "alee", "intrare", "fundatura", "stradela", "pasaj", "prelungire", "piata", "piateta":
		return true
	}
	return false
}

// titles are ranks, professions and honorifics that the register and OSM write
// inconsistently ("G-ral Eremia Grigorescu" / "Eremia Grigorescu"); they are dropped from
// names. Two-token spellings come from hyphenated abbreviations ("G-ral", "M-sal"); the
// list includes libpostal's Romanian personal titles.
var titles = map[string]bool{
	"general": true, "gen": true, "g ral": true, "gral": true,
	"doctor": true, "dr": true, "profesor": true, "prof": true,
	"locotenent": true, "lt": true, "sublocotenent": true, "slt": true,
	"sergent": true, "sg": true, "serg": true, "soldat": true, "sold": true,
	"caporal": true, "capitan": true, "cpt": true, "cap": true,
	"colonel": true, "col": true, "maior": true, "mr": true, "plutonier": true, "plt": true, "plut": true,
	"major": true, "maj": true, "mj": true, "fruntas": true, "frt": true, "sld": true, "sublt": true,
	"comandor": true, "cdor": true, "amiral": true, "contraamiral": true, "viceamiral": true,
	"contra amiral": true, "vice amiral": true, "maresal": true, "m sal": true,
	"aviator": true, "av": true, "inginer": true, "ing": true, "arhitect": true, "arh": true,
	"academician": true, "acad": true, "invatator": true, "inv": true,
	"preot": true, "pr": true, "mitropolit": true, "poet": true, "pictor": true, "sculptor": true,
	"cronicar": true, "spatar": true, "erou": true, "martir": true, "voievod": true, "voevod": true,
}

// saints are dropped from names like titles, but leave a saint's name rather than a
// person's ("Sfântul Gheorghe"): no first names were left out. Sfânt is also written in
// the pre-1993 spelling ("Sfint").
var saints = map[string]bool{
	"sfantul": true, "sfanta": true, "sfintii": true, "sfant": true, "sfint": true, "sfinta": true,
	"sfintul": true, "sfantu": true, "sfintu": true, "sf": true,
}

// riverBanks are the banks OSM adds to an embankment's name and the register leaves out
// (Splai Bahlui Mal Drept / SPLAI BAHLUI); they are dropped from names.
var riverBanks = map[string]bool{"mal drept": true, "mal stang": true}

// abbreviationExpansions turn hyphenated abbreviations of first names and honorifics into the full
// word (D-NA STANCA, D-TRU MILEA).
var abbreviationExpansions = map[string]string{"c tin": "constantin", "d tru": "dumitru", "d na": "doamna"}

// areaDesignations introduce a named area instead of a street.
var areaDesignations = newSynonyms(map[string][]string{
	"zona":      {"zona", "zona industriala", "zona comerciala"},
	"parc":      {"parc industrial", "parcul industrial", "parc logistic", "parcul logistic", "parc tehnologic"},
	"platforma": {"platforma", "platforma industriala"},
	"cartier":   {"cartier", "cartierul", "cart", "car"}, // CAR. BUNĂ ZIUA
	"complex":   {"complex", "complexul", "complex turistic", "complexul turistic"},
	"statiune":  {"statiunea", "statiune"},
	"tabara":    {"tabara"},
	"cabana":    {"cabana"},
	"incinta":   {"incinta"},
	"ansamblu":  {"ansamblul rezidential", "ansamblu rezidential"},
})

// localityDesignations in the street field mean there is no street.
var localityDesignations = newSynonyms(map[string][]string{
	"sat":    {"sat", "satul", "loc", "localitatea"},
	"comuna": {"comuna", "com", "oras", "orasul", "municipiul", "mun"},
	"dn":     {"drumul national", "drum national"},
	"dj":     {"drumul judetean", "drum judetean"},
	"km":     {"km"}, // a kilometre alone (see Number.Kilometres)
})

// notePattern matches notes: remarks in parentheses, which the register and OSM add to
// street names: "PELBARTUS (DE TIMISOARA)", "Strada Martir Cornel Popescu (1918)". An
// unclosed one runs to the end ("MARTIRILOR 1989 (CABINET MEDICAL NR.1"). They are
// sometimes part of the name ("Strada Constantin (Costache) Negruzzi", MARIN TEODORESCU
// (ZAVAIDOC)), so names are compared with them first, and without them last (see
// Street.UnnotedKey).
var notePattern = regexp.MustCompile(`\([^)]*(\)|$)`)

// withoutNotes drops the notes of a street name (see notePattern).
func withoutNotes(rawStreet string) string { return notePattern.ReplaceAllString(rawStreet, " ") }

var roadRefPattern = regexp.MustCompile(`^(dn|dj|dc|dr|e)\d+[a-z]?$`)

// ParseStreet normalizes a street as written in the register or in OSM.
func ParseStreet(rawStreet string) Street {
	street := parseStreet(rawStreet)
	if rawUnnoted := withoutNotes(rawStreet); rawUnnoted != rawStreet && street.Kind == NamedStreet {
		if unnotedStreet := parseStreet(rawUnnoted); unnotedStreet.Kind == NamedStreet && unnotedStreet.NameKey != street.NameKey {
			street.UnnotedKey = unnotedStreet.NameKey
		}
	}
	return street
}

func parseStreet(rawStreet string) Street {
	streetTokens := tokenize(rawStreet)
	if len(streetTokens) == 0 {
		return Street{Kind: NoStreet}
	}
	if roadKey := roadKeyOf(streetTokens); roadKey != "" {
		return Street{Kind: NamedStreet, NameKey: roadKey, NameWords: []string{roadKey}}
	}
	// A designation followed by a connective begins a name: "Comuna din Paris" is a street.
	if designatedTokens, designation, ok := localityDesignations.cutPrefix(streetTokens); ok && !(len(designatedTokens) > 0 && connectives[designatedTokens[0]]) {
		switch designation {
		case "sat":
			return Street{Kind: NoStreet, villageKey: strings.Join(designatedTokens, " ")}
		case "dn", "dj":
			if len(designatedTokens) > 0 {
				return parseStreet(designation + " " + strings.Join(designatedTokens, " ")) // "Drumul Național 1" is DN 1
			}
			return Street{Kind: NoStreet}
		default:
			return Street{Kind: NoStreet}
		}
	}
	street := Street{Kind: NamedStreet}
	// "Str. Calea Bucureşti": the more specific second type wins.
	for range 2 {
		untypedTokens, streetType, ok := streetTypes.cutPrefix(streetTokens)
		if !ok || len(untypedTokens) == 0 {
			break
		}
		streetTokens, street.Type = untypedTokens, streetType
	}
	// A type written last: "Rét utca", "Kossuth Lajos út", "SILVESTRU STRĂPUNGERE".
	if tokenCount := len(streetTokens); tokenCount > 1 {
		if streetType, ok := trailingStreetTypes[streetTokens[tokenCount-1]]; ok {
			streetTokens = streetTokens[:tokenCount-1]
			if street.Type == "" {
				street.Type = streetType
			}
		}
	}
	if areaTokens, _, ok := areaDesignations.cutPrefix(streetTokens); ok {
		areaKeyWords, _ := nameTokens(areaTokens)
		return Street{Kind: NamedArea, NameKey: strings.Join(areaKeyWords, " "), NameWords: areaKeyWords}
	}
	street.NameWords, street.Titled = nameTokens(withOrdinalName(streetTokens))
	street.NameKey = strings.Join(street.NameWords, " ")
	if street.NameKey == "" {
		return Street{Kind: NoStreet}
	}
	return street
}

// HasStreetType reports whether a name starts with a street type ("Strada Cartier 1 Mai",
// not "Parcul Industrial Hunedoara").
func HasStreetType(rawName string) bool {
	_, _, ok := streetTypes.cutPrefix(tokenize(rawName))
	return ok
}

// NormalizeName returns the match key of a settlement, area or UAT name.
func NormalizeName(rawName string) string {
	keyWords, _ := nameTokens(tokenize(rawName))
	return strings.Join(keyWords, " ")
}

// nameTokens drops titles and saints, the year of a date ("1 Decembrie 1918" -> "1
// decembrie", which streets are named with and without) and the definite article (see
// withoutArticle), and writes every word in its variant's form (see nameVariants). Titles
// are kept when the name would otherwise be empty ("Strada Erou"), and a year that is not
// part of a date is part of the name ("Anul 1864"). titled reports whether a title, not a
// saint, was dropped.
func nameTokens(cleanedTokens []string) (keyWords []string, titled bool) {
	for i := 0; i < len(cleanedTokens); i++ {
		if i+1 < len(cleanedTokens) && riverBanks[cleanedTokens[i]+" "+cleanedTokens[i+1]] {
			i++
			continue
		}
		if i+1 < len(cleanedTokens) && titles[cleanedTokens[i]+" "+cleanedTokens[i+1]] {
			i++
			titled = true
			continue
		}
		switch {
		case titles[cleanedTokens[i]]:
			titled = true
		case !saints[cleanedTokens[i]]:
			keyWords = append(keyWords, cleanedTokens[i])
		}
	}
	if len(keyWords) == 0 {
		keyWords, titled = slices.Clone(cleanedTokens), false
	}
	for i, keyWord := range keyWords {
		keyWords[i] = nameVariant(keyWord)
	}
	if wordCount := len(keyWords); wordCount > 1 && monthNames[keyWords[wordCount-2]] && isDateYear(keyWords[wordCount-1]) {
		keyWords = keyWords[:wordCount-1] // "1 Decembrie 1918", "16-22 DEC.89"
	}
	for i, keyWord := range keyWords {
		keyWords[i] = withoutArticle(keyWord)
	}
	return keyWords, titled
}

// withoutArticle drops the definite article that names carry inconsistently: "Sectorul",
// "Sector"; "Viteazul", "Viteazu", "Viteaz". The article follows a consonant, so "Plaiu"
// or "Ceahlău" keep their "u". Words that merely end in a consonant and "u" ("Eminescu")
// lose it too, on both sides alike, so comparisons are unaffected.
func withoutArticle(word string) string {
	stem := word
	switch {
	case len(word) > 4 && strings.HasSuffix(word, "ul"):
		stem = strings.TrimSuffix(word, "ul")
	case len(word) > 3 && strings.HasSuffix(word, "u"):
		stem = strings.TrimSuffix(word, "u")
	default:
		return word
	}
	if lastLetter := stem[len(stem)-1]; lastLetter >= 'a' && lastLetter <= 'z' && !isVowel(lastLetter) {
		return stem
	}
	return word
}

// tokenize splits a raw name into cleaned words, with the hyphenated abbreviations
// written out (see abbreviationExpansions): "D-tru Milea" -> "dumitru", "milea".
func tokenize(rawName string) []string { return strings.Fields(expandAbbreviations(Clean(rawName))) }

func expandAbbreviations(cleanedName string) string {
	padded := " " + cleanedName + " "
	for abbreviation, fullWord := range abbreviationExpansions {
		padded = strings.ReplaceAll(padded, " "+abbreviation+" ", " "+fullWord+" ")
	}
	return strings.TrimSpace(padded)
}

// roadNumber is the number of a road written apart from its letters: "65b" in "DN 65B".
var roadNumber = regexp.MustCompile(`^\d+[a-z]?$`)

// roadKeyOf returns the key of a road written by its number, "dn69" for "DN 69" or "DN69",
// "dj709b" for "DJ 709 B"; "" for anything else. Words after the number (a kilometre, a
// side) are left out.
func roadKeyOf(streetTokens []string) string {
	if roadRefPattern.MatchString(streetTokens[0]) {
		return streetTokens[0]
	}
	if len(streetTokens) < 2 || !slices.Contains([]string{"dn", "dj", "dc"}, streetTokens[0]) || !roadNumber.MatchString(streetTokens[1]) {
		return ""
	}
	roadKey := streetTokens[0] + streetTokens[1]
	if len(streetTokens) > 2 && isDigits(streetTokens[1]) && len(streetTokens[2]) == 1 && isLetters(streetTokens[2]) {
		roadKey += streetTokens[2]
	}
	return roadKey
}

var monthNames = map[string]bool{
	"ianuarie": true, "februarie": true, "martie": true, "aprilie": true, "mai": true, "iunie": true,
	"iulie": true, "august": true, "septembrie": true, "octombrie": true, "noiembrie": true, "decembrie": true,
}

// isDateYear reports whether keyWord can be the year of a date: written in full, from
// 1800 to 2099 ("1 Decembrie 1918"), or in two digits ("DEC.89").
func isDateYear(keyWord string) bool {
	switch len(keyWord) {
	case 2:
		return isDigits(keyWord)
	case 4:
		return isDigits(keyWord) && (keyWord[:2] == "18" || keyWord[:2] == "19" || keyWord[:2] == "20")
	}
	return false
}

func isDigits(text string) bool {
	if text == "" {
		return false
	}
	for _, char := range text {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

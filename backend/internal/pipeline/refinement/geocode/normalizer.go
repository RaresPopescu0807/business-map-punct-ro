package geocode

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
)

type numberedPoint struct {
	num float64
	pt  geo.Point
}

type StreetPolyline struct {
	Points   []geo.Point
	CumDists []float64
	Length   float64
	MinNum   float64
	MaxNum   float64
}

// InterpolateAtRatio linearly interpolates coordinates along the polyline at distance ratio t (0.0 to 1.0).
func (sp *StreetPolyline) InterpolateAtRatio(t float64) geo.Point {
	if len(sp.Points) == 0 {
		return geo.Point{}
	}
	if len(sp.Points) == 1 {
		return sp.Points[0]
	}
	if t < 0.03 {
		t = 0.03
	}
	if t > 0.97 {
		t = 0.97
	}
	targetDist := t * sp.Length
	for i := 1; i < len(sp.CumDists); i++ {
		if sp.CumDists[i] >= targetDist {
			segLen := sp.CumDists[i] - sp.CumDists[i-1]
			if segLen <= 0 {
				return sp.Points[i]
			}
			frac := (targetDist - sp.CumDists[i-1]) / segLen
			return geo.Point{
				Lat: sp.Points[i-1].Lat + frac*(sp.Points[i].Lat-sp.Points[i-1].Lat),
				Lon: sp.Points[i-1].Lon + frac*(sp.Points[i].Lon-sp.Points[i-1].Lon),
			}
		}
	}
	return sp.Points[len(sp.Points)-1]
}

var titleExpansions = map[string]string{
	"dr":    "doctor",
	"sg":    "sergent",
	"serg":  "sergent",
	"lt":    "locotenent",
	"locot": "locotenent",
	"g ral": "general",
	"gral":  "general",
	"gen":   "general",
	"cpt":   "capitan",
	"cap":   "capitan",
	"ing":   "inginer",
	"prof":  "profesor",
	"sold":  "soldat",
	"c tin": "constantin",
	"ctin":  "constantin",
	"al":    "alexandru",
	"m sal": "maresal",
	"msal":  "maresal",
	"col":   "colonel",
	"pr":    "preot",
	"sf":    "sfantul",
	"acad":  "academician",
	"arh":   "arhitect",
}

var titleWords = map[string]bool{
	"dr": true, "doctor": true,
	"sg": true, "serg": true, "sergent": true,
	"lt": true, "locot": true, "locotenent": true,
	"g ral": true, "gral": true, "gen": true, "general": true,
	"cpt": true, "cap": true, "capitan": true,
	"ing": true, "inginer": true,
	"prof": true, "profesor": true,
	"sold": true, "soldat": true,
	"col": true, "colonel": true,
	"pr": true, "preot": true,
	"sf": true, "sfantul": true,
	"acad": true, "academician": true,
	"arh": true, "arhitect": true,
	"m sal": true, "msal": true, "maresal": true,
	"caporal": true, "cpr": true,
	"maior": true, "mr": true,
	"comandor": true, "cmd": true,
	"erou": true, "eroi": true,
	"invatator": true, "inv": true,
}

var streetSynonyms = map[string][]string{
	"navodari":               {"mamaia nord", "bulevardul mamaia nord", "bulevardul navodari"},
	"mamaia nord":            {"navodari", "bulevardul mamaia nord", "bulevardul navodari"},
	"mamaia sat":             {"navodari", "bulevardul mamaia nord"},
	"pantelimon":             {"soseaua pantelimon"},
	"fundeni":                {"soseaua fundeni"},
	"afumati":                {"soseaua afumati", "calea afumati"},
	"morarilor":              {"soseaua morarilor"},
	"stefan cel mare":        {"soseaua stefan cel mare", "bulevardul stefan cel mare"},
	"mihai bravu":            {"soseaua mihai bravu", "bulevardul mihai bravu"},
	"iancului":               {"soseaua iancului"},
	"alexandriei":            {"soseaua alexandriei"},
	"drumul taberei":         {"bulevardul drumul taberei"},
	"ghencea":                {"prelungirea ghencea", "bulevardul ghencea"},
	"prelungirea ghencea":    {"ghencea"},
	"valea cascadelor":       {"bulevardul valea cascadelor"},
	"timisoara":              {"bulevardul timisoara"},
	"preciziei":              {"bulevardul preciziei"},
	"uverturii":              {"bulevardul uverturii"},
	"camil ressu":            {"camil resu"},
	"theodor pallady":        {"teodor pallady"},
	"teodor pallady":         {"theodor pallady"},
	"theodor aman":           {"teodor aman"},
	"teodor aman":            {"theodor aman"},
	"nicolae grigorescu":     {"grigorescu"},
	"liviu rebreanu":         {"rebreanu"},
	"baba novac":             {"novac baba"},
	"constantin brancoveanu": {"brancoveanu"},
	"alexandru obregia":      {"obregia"},
	"gheorghe sincai":        {"sincai"},
	"marasti":                {"bulevardul marasti"},
	"marasesti":              {"bulevardul marasesti"},
	"poligrafiei":            {"bulevardul poligrafiei"},
	"expozitiei":             {"bulevardul expozitiei"},
	"aerogarii":              {"bulevardul aerogarii"},
	"aviatiei":               {"bulevardul aviatiei"},
	"nordului":               {"soseaua nordului"},
	"kiseleff":               {"soseaua kiseleff"},
	"avram iancu":            {"iancu avram"},
	"cuza voda":              {"alexandru ioan cuza", "al ioan cuza"},
	"alexandru ioan cuza":    {"cuza voda"},
	"al i cuza":              {"alexandru ioan cuza", "cuza voda"},
	"a i cuza":               {"alexandru ioan cuza", "cuza voda"},
	"alexandru i cuza":       {"alexandru ioan cuza", "cuza voda"},
	"tudorica popescu":       {"tudor popescu"},
	"vasile alecsandri":      {"alecsandri"},
	"alecsandri":             {"vasile alecsandri"},
	"grigore alexandrescu":   {"alexandrescu"},
	"alexandrescu":           {"grigore alexandrescu"},
	"rebreanu":               {"liviu rebreanu"},
	"nicolae balcescu":       {"balcescu"},
	"balcescu":               {"nicolae balcescu"},
	"mihai viteazu":          {"mihai viteazul"},
	"mihai viteazul":         {"mihai viteazu"},
	"mircea cel batran":      {"mircea cel batrin"},
	"mircea cel batrin":      {"mircea cel batran"},
}

var trailingNumberRegex = regexp.MustCompile(`(?i)\s+(?:nr\.?\s*)?(\d+[a-z]?(?:/\w+)?)$`)

// extractEmbeddedNumber extracts a house number embedded at the end of a street string if num is empty.
func extractEmbeddedNumber(street, houseNumber string) (string, string) {
	if houseNumber != "" {
		return street, houseNumber
	}
	matches := trailingNumberRegex.FindStringSubmatch(strings.TrimSpace(street))
	if len(matches) > 1 {
		cleanedStreet := strings.TrimSpace(street[:len(street)-len(matches[0])])
		return cleanedStreet, matches[1]
	}
	return street, houseNumber
}

type variantCollector struct {
	seen     map[string]bool
	variants []string
}

func newVariantCollector() *variantCollector {
	return &variantCollector{
		seen:     make(map[string]bool),
		variants: make([]string, 0, 16),
	}
}

func (vc *variantCollector) Add(variant string) {
	variant = strings.TrimSpace(variant)
	if variant != "" && !vc.seen[variant] {
		vc.seen[variant] = true
		vc.variants = append(vc.variants, variant)
	}
}

// normalizeStreetVariants generates phonetic, title-expanded, prefix-stripped, and synonym variants.
func normalizeStreetVariants(street string) []string {
	cleaned := geo.CleanText(street)
	if cleaned == "" {
		return nil
	}

	prefixesToStrip := []string{
		"bulevardul ", "b dul ", "bld ", "bd ", "bdul ", "bulevard ",
		"strada ", "str ",
		"calea ", "cal ",
		"aleea ", "al ",
		"intrarea ", "intr ",
		"soseaua ", "sos ",
		"piata ", "p ta ", "pta ",
		"splaiul ", "spl ",
		"fundatura ", "fdt ",
		"pasajul ", "psj ",
		"drumul ",
		"prelungirea ", "prel ",
		"podul ", "parcul ",
	}

	if hyphenIdx := strings.Index(street, "-"); hyphenIdx > 0 {
		leftPart := strings.ToLower(street[:hyphenIdx])
		if strings.Contains(leftPart, "cart") || strings.Contains(leftPart, "zona") || strings.Contains(leftPart, "parc") {
			cleaned = geo.CleanText(street[hyphenIdx+1:])
		}
	}

	collector := newVariantCollector()
	rawCleaned := cleaned

	for {
		stripped := false
		for _, prefix := range prefixesToStrip {
			if strings.HasPrefix(cleaned, prefix) {
				if prefix != "strada " && prefix != "str " {
					collector.Add(cleaned)
				}
				cleaned = strings.TrimSpace(strings.TrimPrefix(cleaned, prefix))
				if cleaned != "" {
					collector.Add(cleaned)
				}
				stripped = true
				break
			}
		}
		if !stripped {
			break
		}
	}

	if rawCleaned != "" && !strings.HasPrefix(rawCleaned, "str ") && !strings.HasPrefix(rawCleaned, "strada ") {
		collector.Add(rawCleaned)
	}

	words := strings.Fields(cleaned)
	if len(words) == 0 {
		return collector.variants
	}

	baseStreet := strings.Join(words, " ")
	collector.Add(baseStreet)

	// 1. Expand Romanian titles
	expandedWords := make([]string, len(words))
	hasTitle := false
	for i, word := range words {
		if expandedTitle, exists := titleExpansions[word]; exists {
			expandedWords[i] = expandedTitle
			hasTitle = true
		} else {
			expandedWords[i] = word
		}
	}
	if hasTitle {
		collector.Add(strings.Join(expandedWords, " "))
	}

	// 2. Strip Romanian titles
	currentWords := words
	for len(currentWords) > 1 && titleWords[currentWords[0]] {
		currentWords = currentWords[1:]
		collector.Add(strings.Join(currentWords, " "))
	}
	if hasTitle {
		currentExpanded := expandedWords
		for len(currentExpanded) > 1 && titleWords[currentExpanded[0]] {
			currentExpanded = currentExpanded[1:]
			collector.Add(strings.Join(currentExpanded, " "))
		}
	}

	// 3. Surname / First name inversion
	if len(words) == 2 {
		collector.Add(words[1] + " " + words[0])
		if hasTitle {
			collector.Add(expandedWords[1] + " " + expandedWords[0])
		}
		if len(words[1]) > 3 {
			collector.Add(words[1])
		}
	}

	// 4. Trailing Romanian definite article variants
	for _, current := range []string{baseStreet, strings.Join(expandedWords, " ")} {
		if strings.HasSuffix(current, "u") && !strings.HasSuffix(current, "eu") {
			collector.Add(current + "l")
		} else if strings.HasSuffix(current, "ul") {
			collector.Add(strings.TrimSuffix(current, "l"))
		}
	}

	// 5. Look up street synonyms from dictionary
	var synonymsToAdd []string
	for _, variant := range collector.variants {
		if synonyms, exists := streetSynonyms[variant]; exists {
			synonymsToAdd = append(synonymsToAdd, synonyms...)
		}
	}
	for _, synonym := range synonymsToAdd {
		collector.Add(synonym)
	}

	return collector.variants
}

var blockRegex = regexp.MustCompile(`(?i)\b(?:bl\.?|bloc(?:ul)?)\s*([a-z0-9_\-\.\/]+)`)
var zoneRegex = regexp.MustCompile(`(?i)\b(?:zona|cartierul|cart\.?|parcul industrial|parc industrial)\s+([a-z0-9_\-\.\s]+)`)

// extractBlock identifies building block identifiers from street, number, or address strings.
func extractBlock(street, houseNumber, fullAddress string) string {
	combined := fmt.Sprintf("%s %s %s", street, houseNumber, fullAddress)
	matches := blockRegex.FindStringSubmatch(combined)
	if len(matches) > 1 {
		cleanedBlock := geo.CleanText(matches[1])
		cleanedBlock = strings.TrimPrefix(cleanedBlock, "bl ")
		cleanedBlock = strings.TrimPrefix(cleanedBlock, "bloc ")
		return strings.TrimSpace(cleanedBlock)
	}
	return ""
}

// extractZone identifies named neighborhoods or industrial zones from a street or address string.
func extractZone(street string) (string, bool) {
	matches := zoneRegex.FindStringSubmatch(street)
	if len(matches) > 1 {
		zone := geo.CleanText(matches[1])
		for _, stopWord := range []string{"str", "strada", "nr", "numar", "bl", "bloc"} {
			if stopIdx := strings.Index(zone, " "+stopWord+" "); stopIdx > 0 {
				zone = zone[:stopIdx]
			}
		}
		zone = strings.TrimSpace(zone)
		if len(zone) > 2 {
			return zone, true
		}
	}
	return "", false
}

// getDistinctiveTokens extracts meaningful keywords (excluding short words and titles) for fuzzy matching.
func getDistinctiveTokens(street string) []string {
	variants := normalizeStreetVariants(street)
	if len(variants) == 0 {
		return nil
	}
	words := strings.Fields(variants[0])
	var tokens []string
	for _, word := range words {
		if len(word) > 3 && !titleWords[word] {
			tokens = append(tokens, word)
		}
	}
	return tokens
}

// computeTokenOverlap calculates the count and ratio of shared tokens between two token sets.
func computeTokenOverlap(tokensA, tokensB []string) (int, float64) {
	if len(tokensA) == 0 || len(tokensB) == 0 {
		return 0, 0
	}
	lookup := make(map[string]bool, len(tokensB))
	for _, token := range tokensB {
		lookup[token] = true
	}
	matchCount := 0
	for _, token := range tokensA {
		if lookup[token] {
			matchCount++
		}
	}
	maxLen := len(tokensA)
	if len(tokensB) > maxLen {
		maxLen = len(tokensB)
	}
	return matchCount, float64(matchCount) / float64(maxLen)
}

// parseNumber parses numeric values from house number strings (e.g., "12A" -> ("12a", 12.0)).
func parseNumber(rawNumber string) (string, float64) {
	trimmed := strings.ToLower(strings.TrimSpace(rawNumber))
	var digits []rune
	for _, character := range trimmed {
		if character >= '0' && character <= '9' {
			digits = append(digits, character)
		} else if len(digits) > 0 {
			break
		}
	}
	if len(digits) == 0 {
		return geo.CleanText(trimmed), 0
	}
	numericValue, _ := strconv.ParseFloat(string(digits), 64)
	return geo.CleanText(trimmed), numericValue
}

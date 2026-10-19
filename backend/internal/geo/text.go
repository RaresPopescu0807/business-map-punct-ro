package geo

import (
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

var removeDiacriticsTransformer = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

// StripDiacritics removes diacritical marks from Romanian characters (e.g., ă, â, î, ș, ț).
func StripDiacritics(s string) string {
	res, _, err := transform.String(removeDiacriticsTransformer, s)
	if err != nil {
		return s
	}
	return res
}

// CleanText normalizes text by lowercasing, stripping diacritics, and collapsing punctuation.
func CleanText(s string) string {
	s = strings.ToLower(StripDiacritics(strings.TrimSpace(s)))
	s = strings.ReplaceAll(s, "-", " ")
	s = strings.ReplaceAll(s, ".", " ")
	s = strings.ReplaceAll(s, "'", " ")
	s = strings.ReplaceAll(s, ",", " ")
	return strings.Join(strings.Fields(s), " ")
}

// GetCandidateCities expands a locality string into candidate search tokens and aliases.
func GetCandidateCities(loc string) []string {
	clean := CleanText(loc)
	if strings.Contains(clean, "bucuresti") || strings.HasPrefix(clean, "sector") {
		return []string{"bucuresti"}
	}

	var candidates []string
	seen := make(map[string]bool)

	add := func(c string) {
		prefixes := []string{
			"municipiul ", "mun ", "orasul ", "oras ", "comuna ", "com ",
			"satul ", "sat ", "loc ", "localitatea ",
		}
		for _, p := range prefixes {
			c = strings.TrimPrefix(c, p)
		}
		c = strings.TrimSpace(c)
		if c != "" && len(c) > 1 && !seen[c] {
			seen[c] = true
			candidates = append(candidates, c)
		}
	}

	parts := strings.FieldsFunc(loc, func(r rune) bool {
		return r == ',' || r == ';'
	})
	for _, part := range parts {
		cPart := CleanText(part)
		add(cPart)
		if strings.Contains(part, "-") {
			for _, sp := range strings.Split(part, "-") {
				add(CleanText(sp))
			}
		}
	}
	add(clean)
	if strings.Contains(clean, "-") {
		for _, sp := range strings.Split(clean, "-") {
			add(CleanText(sp))
		}
	}

	if strings.Contains(clean, "navodari") {
		add("mamaia sat")
		add("mamaia nord")
	}
	if strings.Contains(clean, "mamaia sat") || strings.Contains(clean, "mamaia nord") {
		add("navodari")
	}

	if strings.Contains(loc, "î") || strings.Contains(loc, "Î") {
		locA := strings.ReplaceAll(strings.ReplaceAll(loc, "î", "â"), "Î", "Â")
		partsA := strings.FieldsFunc(locA, func(r rune) bool {
			return r == ',' || r == ';'
		})
		for _, part := range partsA {
			add(CleanText(part))
		}
		add(CleanText(locA))
	}
	if strings.Contains(loc, "â") || strings.Contains(loc, "Â") {
		locI := strings.ReplaceAll(strings.ReplaceAll(loc, "â", "î"), "Â", "Î")
		partsI := strings.FieldsFunc(locI, func(r rune) bool {
			return r == ',' || r == ';'
		})
		for _, part := range partsI {
			add(CleanText(part))
		}
		add(CleanText(locI))
	}

	return candidates
}

// MajorMunicipalities holds known centroid coordinates for the 41 county seats and Bucharest.
var MajorMunicipalities = map[string]Point{
	"bucuresti":      {Lat: 44.4268, Lon: 26.1025},
	"cluj napoca":    {Lat: 46.7712, Lon: 23.6236},
	"timisoara":      {Lat: 45.7537, Lon: 21.2257},
	"iasi":           {Lat: 47.1585, Lon: 27.6014},
	"constanta":      {Lat: 44.1807, Lon: 28.6343},
	"brasov":         {Lat: 45.6580, Lon: 25.6012},
	"craiova":        {Lat: 44.3302, Lon: 23.7949},
	"galati":         {Lat: 45.4353, Lon: 28.0080},
	"oradea":         {Lat: 47.0465, Lon: 21.9189},
	"ploiesti":       {Lat: 44.9367, Lon: 26.0129},
	"braila":         {Lat: 45.2652, Lon: 27.9595},
	"arad":           {Lat: 46.1866, Lon: 21.3123},
	"pitesti":        {Lat: 44.8565, Lon: 24.8692},
	"sibiu":          {Lat: 45.7983, Lon: 24.1256},
	"bacau":          {Lat: 46.5670, Lon: 26.9146},
	"targu mures":    {Lat: 46.5456, Lon: 24.5625},
	"baia mare":      {Lat: 47.6592, Lon: 23.5795},
	"buzau":          {Lat: 45.1500, Lon: 26.8333},
	"botosani":       {Lat: 47.7417, Lon: 26.6667},
	"satu mare":      {Lat: 47.7900, Lon: 22.8900},
	"ramnicu valcea": {Lat: 45.0997, Lon: 24.3693},
	"suceava":        {Lat: 47.6514, Lon: 26.2556},
	"piatra neamt":   {Lat: 46.9275, Lon: 26.3708},
	"focsani":        {Lat: 45.6961, Lon: 27.1839},
	"targu jiu":      {Lat: 45.0389, Lon: 23.2747},
	"tulcea":         {Lat: 45.1797, Lon: 28.8042},
	"targoviste":     {Lat: 44.9254, Lon: 25.4568},
	"resita":         {Lat: 45.3008, Lon: 21.8892},
	"bistrita":       {Lat: 47.1333, Lon: 24.5000},
	"slatina":        {Lat: 44.4300, Lon: 24.3600},
	"calarasi":       {Lat: 44.2000, Lon: 27.3333},
	"giurgiu":        {Lat: 43.9000, Lon: 25.9667},
	"deva":           {Lat: 45.8833, Lon: 22.9000},
	"alba iulia":     {Lat: 46.0667, Lon: 23.5833},
	"zalau":          {Lat: 47.1833, Lon: 23.0500},
	"sfantu gheorghe":{Lat: 45.8667, Lon: 25.7833},
	"slobozia":       {Lat: 44.5667, Lon: 27.3667},
	"alexandria":     {Lat: 43.9667, Lon: 25.3333},
	"miercurea ciuc": {Lat: 46.3600, Lon: 25.8000},
	"vaslui":         {Lat: 46.6383, Lon: 27.7278},
}

// IsUrbanLocality returns true if the locality represents a city or municipality.
func IsUrbanLocality(loc string) bool {
	clean := CleanText(loc)
	if strings.Contains(clean, "bucuresti") || strings.HasPrefix(clean, "sector") {
		return true
	}
	if strings.Contains(clean, "municipiul") || strings.HasPrefix(clean, "mun ") || strings.HasPrefix(clean, "mun.") ||
		strings.Contains(clean, "orasul") || strings.HasPrefix(clean, "oras ") || strings.HasPrefix(clean, "oras.") {
		return true
	}
	for muni := range MajorMunicipalities {
		if strings.Contains(clean, muni) {
			return true
		}
	}
	return false
}

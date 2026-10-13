package main

import (
	"bufio"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/qedus/osmpbf"
)

type numberedPoint struct {
	num float64
	pt  Point
}

type StreetPolyline struct {
	Points   []Point
	CumDists []float64
	Length   float64
	MinNum   float64
	MaxNum   float64
}

func (sp *StreetPolyline) InterpolateAtRatio(t float64) Point {
	if len(sp.Points) == 0 {
		return Point{}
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
			return Point{
				Lat: sp.Points[i-1].Lat + frac*(sp.Points[i].Lat-sp.Points[i-1].Lat),
				Lon: sp.Points[i-1].Lon + frac*(sp.Points[i].Lon-sp.Points[i-1].Lon),
			}
		}
	}
	return sp.Points[len(sp.Points)-1]
}

var titleExpansions = map[string]string{
	"dr":        "doctor",
	"sg":        "sergent",
	"serg":      "sergent",
	"lt":        "locotenent",
	"locot":     "locotenent",
	"g ral":     "general",
	"gral":      "general",
	"gen":       "general",
	"cpt":       "capitan",
	"cap":       "capitan",
	"ing":       "inginer",
	"prof":      "profesor",
	"sold":      "soldat",
	"c tin":     "constantin",
	"ctin":      "constantin",
	"al":        "alexandru",
	"m sal":     "maresal",
	"msal":      "maresal",
	"col":       "colonel",
	"pr":        "preot",
	"sf":        "sfantul",
	"acad":      "academician",
	"arh":       "arhitect",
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
	"navodari":                   {"mamaia nord", "bulevardul mamaia nord", "bulevardul navodari"},
	"mamaia nord":                {"navodari", "bulevardul mamaia nord", "bulevardul navodari"},
	"mamaia sat":                 {"navodari", "bulevardul mamaia nord"},
	"pantelimon":                 {"soseaua pantelimon"},
	"fundeni":                    {"soseaua fundeni"},
	"afumati":                    {"soseaua afumati", "calea afumati"},
	"morarilor":                  {"soseaua morarilor"},
	"stefan cel mare":            {"soseaua stefan cel mare", "bulevardul stefan cel mare"},
	"mihai bravu":                {"soseaua mihai bravu", "bulevardul mihai bravu"},
	"iancului":                   {"soseaua iancului"},
	"alexandriei":                {"soseaua alexandriei"},
	"drumul taberei":             {"bulevardul drumul taberei"},
	"ghencea":                    {"prelungirea ghencea", "bulevardul ghencea"},
	"prelungirea ghencea":        {"ghencea"},
	"valea cascadelor":           {"bulevardul valea cascadelor"},
	"timisoara":                  {"bulevardul timisoara"},
	"preciziei":                  {"bulevardul preciziei"},
	"uverturii":                  {"bulevardul uverturii"},
	"camil ressu":                {"camil resu"},
	"theodor pallady":            {"teodor pallady"},
	"teodor pallady":             {"theodor pallady"},
	"theodor aman":               {"teodor aman"},
	"teodor aman":                {"theodor aman"},
	"nicolae grigorescu":         {"grigorescu"},
	"liviu rebreanu":             {"rebreanu"},
	"baba novac":                 {"novac baba"},
	"constantin brancoveanu":     {"brancoveanu"},
	"alexandru obregia":          {"obregia"},
	"gheorghe sincai":            {"sincai"},
	"marasti":                    {"bulevardul marasti"},
	"marasesti":                  {"bulevardul marasesti"},
	"poligrafiei":                {"bulevardul poligrafiei"},
	"expozitiei":                 {"bulevardul expozitiei"},
	"aerogarii":                  {"bulevardul aerogarii"},
	"aviatiei":                   {"bulevardul aviatiei"},
	"nordului":                   {"soseaua nordului"},
	"kiseleff":                   {"soseaua kiseleff"},
	"avram iancu":                {"iancu avram"},
	"cuza voda":                  {"alexandru ioan cuza", "al ioan cuza"},
	"alexandru ioan cuza":        {"cuza voda"},
	"al i cuza":                   {"alexandru ioan cuza", "cuza voda"},
	"a i cuza":                    {"alexandru ioan cuza", "cuza voda"},
	"alexandru i cuza":            {"alexandru ioan cuza", "cuza voda"},
	"tudorica popescu":            {"tudor popescu"},
	"vasile alecsandri":           {"alecsandri"},
	"alecsandri":                  {"vasile alecsandri"},
	"grigore alexandrescu":        {"alexandrescu"},
	"alexandrescu":                {"grigore alexandrescu"},
	"rebreanu":                    {"liviu rebreanu"},
	"nicolae balcescu":            {"balcescu"},
	"balcescu":                    {"nicolae balcescu"},
	"mihai viteazu":              {"mihai viteazul"},
	"mihai viteazul":             {"mihai viteazu"},
	"mircea cel batran":          {"mircea cel batrin"},
	"mircea cel batrin":          {"mircea cel batran"},
}

var trailingNumberRegex = regexp.MustCompile(`(?i)\s+(?:nr\.?\s*)?(\d+[a-z]?(?:/\w+)?)$`)

func extractEmbeddedNumber(st, num string) (string, string) {
	if num != "" {
		return st, num
	}
	if matches := trailingNumberRegex.FindStringSubmatch(strings.TrimSpace(st)); len(matches) > 1 {
		cleanedStreet := strings.TrimSpace(st[:len(st)-len(matches[0])])
		return cleanedStreet, matches[1]
	}
	return st, num
}

func normalizeStreetVariants(st string) []string {
	clean := cleanText(st)
	if clean == "" {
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

	if idx := strings.Index(st, "-"); idx > 0 {
		left := strings.ToLower(st[:idx])
		if strings.Contains(left, "cart") || strings.Contains(left, "zona") || strings.Contains(left, "parc") {
			clean = cleanText(st[idx+1:])
		}
	}

	seen := make(map[string]bool)
	var variants []string

	addVariant := func(v string) {
		v = strings.TrimSpace(v)
		if v != "" && !seen[v] {
			seen[v] = true
			variants = append(variants, v)
		}
	}

	rawClean := clean
	for {
		stripped := false
		for _, p := range prefixesToStrip {
			if strings.HasPrefix(clean, p) {
				if p != "strada " && p != "str " {
					addVariant(clean)
				}
				clean = strings.TrimSpace(strings.TrimPrefix(clean, p))
				if clean != "" {
					addVariant(clean)
				}
				stripped = true
				break
			}
		}
		if !stripped {
			break
		}
	}
	if rawClean != "" && !strings.HasPrefix(rawClean, "str ") && !strings.HasPrefix(rawClean, "strada ") {
		addVariant(rawClean)
	}

	words := strings.Fields(clean)
	if len(words) == 0 {
		return variants
	}

	base := strings.Join(words, " ")
	addVariant(base)

	// 1. Expand Romanian titles
	expandedWords := make([]string, len(words))
	hasTitle := false
	for i, w := range words {
		if full, ok := titleExpansions[w]; ok {
			expandedWords[i] = full
			hasTitle = true
		} else {
			expandedWords[i] = w
		}
	}
	if hasTitle {
		addVariant(strings.Join(expandedWords, " "))
	}

	// 2. Strip Romanian titles
	currWords := words
	for len(currWords) > 1 && titleWords[currWords[0]] {
		currWords = currWords[1:]
		addVariant(strings.Join(currWords, " "))
	}
	if hasTitle {
		currExp := expandedWords
		for len(currExp) > 1 && titleWords[currExp[0]] {
			currExp = currExp[1:]
			addVariant(strings.Join(currExp, " "))
		}
	}

	// 3. Surname / First name inversion
	if len(words) == 2 {
		addVariant(words[1] + " " + words[0])
		if hasTitle {
			addVariant(expandedWords[1] + " " + expandedWords[0])
		}
		if len(words[1]) > 3 {
			addVariant(words[1])
		}
	}

	// 4. Trailing Romanian definite article variants
	for _, current := range []string{base, strings.Join(expandedWords, " ")} {
		if strings.HasSuffix(current, "u") && !strings.HasSuffix(current, "eu") {
			addVariant(current + "l")
		} else if strings.HasSuffix(current, "ul") {
			addVariant(strings.TrimSuffix(current, "l"))
		}
	}

	// 5. Look up street synonyms from dictionary
	var synToAdd []string
	for _, v := range variants {
		if syns, ok := streetSynonyms[v]; ok {
			for _, syn := range syns {
				synToAdd = append(synToAdd, syn)
			}
		}
	}
	for _, s := range synToAdd {
		addVariant(s)
	}

	return variants
}

var blockRegex = regexp.MustCompile(`(?i)\b(?:bl\.?|bloc(?:ul)?)\s*([a-z0-9_\-\.\/]+)`)
var zoneRegex = regexp.MustCompile(`(?i)\b(?:zona|cartierul|cart\.?|parcul industrial|parc industrial)\s+([a-z0-9_\-\.\s]+)`)

func extractBlock(st, num, fullAddr string) string {
	combined := fmt.Sprintf("%s %s %s", st, num, fullAddr)
	if matches := blockRegex.FindStringSubmatch(combined); len(matches) > 1 {
		b := cleanText(matches[1])
		b = strings.TrimPrefix(b, "bl ")
		b = strings.TrimPrefix(b, "bloc ")
		return strings.TrimSpace(b)
	}
	return ""
}

func extractZone(st string) (string, bool) {
	if matches := zoneRegex.FindStringSubmatch(st); len(matches) > 1 {
		z := cleanText(matches[1])
		for _, stopWord := range []string{"str", "strada", "nr", "numar", "bl", "bloc"} {
			if idx := strings.Index(z, " "+stopWord+" "); idx > 0 {
				z = z[:idx]
			}
		}
		z = strings.TrimSpace(z)
		if len(z) > 2 {
			return z, true
		}
	}
	return "", false
}

func getDistinctiveTokens(st string) []string {
	variants := normalizeStreetVariants(st)
	if len(variants) == 0 {
		return nil
	}
	words := strings.Fields(variants[0])
	var toks []string
	for _, w := range words {
		if len(w) > 3 && !titleWords[w] {
			toks = append(toks, w)
		}
	}
	return toks
}

func computeTokenOverlap(t1, t2 []string) (int, float64) {
	if len(t1) == 0 || len(t2) == 0 {
		return 0, 0
	}
	m := make(map[string]bool)
	for _, x := range t2 {
		m[x] = true
	}
	matched := 0
	for _, x := range t1 {
		if m[x] {
			matched++
		}
	}
	maxLen := len(t1)
	if len(t2) > maxLen {
		maxLen = len(t2)
	}
	return matched, float64(matched) / float64(maxLen)
}

func parseNumber(n string) (string, float64) {
	n = strings.ToLower(strings.TrimSpace(n))
	var digits []rune
	for _, r := range n {
		if r >= '0' && r <= '9' {
			digits = append(digits, r)
		} else if len(digits) > 0 {
			break
		}
	}
	if len(digits) == 0 {
		return cleanText(n), 0
	}
	val, _ := strconv.ParseFloat(string(digits), 64)
	return cleanText(n), val
}

type MatchDetail struct {
	Status      string
	Point       Point
	Description string
}

func RunGeocode(ctx context.Context, pool *pgxpool.Pool, pbfPath string, limit int64, dryRun bool, all bool, batchSize int) error {
	tAll := time.Now()
	fmt.Println("======================================================================")
	fmt.Println("🔬  PIPELINE STEP: HIGH-PRECISION GEOCODER REFINEMENT & MIGRATION")
	fmt.Println("======================================================================")
	if dryRun {
		fmt.Println("ℹ️  Running in DRY-RUN mode (database will not be modified)")
	}
	if limit > 0 {
		fmt.Printf("ℹ️  Limit set to %d companies\n", limit)
	}

	locs, err := loadLocalitati(resolvePath("data/localitati.csv"))
	if err != nil {
		return fmt.Errorf("load localitati: %w", err)
	}
	grid := newLocalityGrid(locs, 0.05)

	cl, err := loadCountyLookup(resolvePath("data/county_boundaries.json"))
	if err != nil {
		return fmt.Errorf("load county boundaries: %w", err)
	}
	fmt.Println("✅ Loaded 42 official county polygons from data/county_boundaries.json")

	// Calculate county centroids
	countyCentroids := make(map[string]Point)
	type cStat struct {
		lat, lon float64
		count    int
	}
	cStats := make(map[string]*cStat)
	for _, l := range locs {
		c := cleanText(l.County)
		if cStats[c] == nil {
			cStats[c] = &cStat{}
		}
		cStats[c].lat += l.Lat
		cStats[c].lon += l.Lon
		cStats[c].count++
	}
	for c, cs := range cStats {
		if cs.count > 0 {
			countyCentroids[c] = Point{Lat: cs.lat / float64(cs.count), Lon: cs.lon / float64(cs.count)}
		}
	}

	isInsideCountyBounds := func(pt Point, county string) bool {
		if pt.Lat == 0 && pt.Lon == 0 {
			return false
		}
		c := cl.FindCounty(pt)
		if c != "" {
			return c == cleanText(county)
		}
		return false
	}

	zipMap := make(map[string]Point, 15000)
	for _, l := range locs {
		if l.Zip != "" {
			zipMap[l.Zip] = Point{Lat: l.Lat, Lon: l.Lon}
		}
	}

	bucharestSectorCentroids := map[string]Point{
		"1": {Lat: 44.4750, Lon: 26.0500},
		"2": {Lat: 44.4500, Lon: 26.1300},
		"3": {Lat: 44.4200, Lon: 26.1550},
		"4": {Lat: 44.3850, Lon: 26.1150},
		"5": {Lat: 44.3950, Lon: 26.0600},
		"6": {Lat: 44.4350, Lon: 26.0200},
	}

	// Step 1: Scan OSM PBF in Two Passes
	pbfPath = resolvePath(pbfPath)
	fmt.Printf("📥 Scanning OpenStreetMap PBF: %s\n", pbfPath)
	tOsm := time.Now()

	f1, err := os.Open(pbfPath)
	if err != nil {
		return fmt.Errorf("open PBF pass 1: %w", err)
	}
	d1 := osmpbf.NewDecoder(f1)
	_ = d1.Start(runtime.GOMAXPROCS(0))

	neededNodes := make(map[int64]bool, 5000000)

	type wayAddr struct {
		street   string
		houseNum string
		city     string
		midNode  int64
	}
	var addrWays []wayAddr

	type wayStreetMeta struct {
		street   string
		city     string
		isInCity string
		nodeIDs  []int64
	}
	var streetWays []wayStreetMeta

	type suburbMeta struct {
		name     string
		city     string
		isInCity string
		nodeIDs  []int64
	}
	var suburbWays []suburbMeta

	type suburbNodeMeta struct {
		name     string
		city     string
		isInCity string
		pt       Point
	}
	var suburbNodes []suburbNodeMeta

	type poiMeta struct {
		name     string
		city     string
		isInCity string
		nodeIDs  []int64
	}
	var poiWays []poiMeta

	type poiNodeMeta struct {
		name     string
		city     string
		isInCity string
		pt       Point
	}
	var poiNodes []poiNodeMeta

	type residentialMeta struct {
		city     string
		isInCity string
		nodeIDs  []int64
	}
	var residentialWays []residentialMeta

	type blockWayMeta struct {
		block    string
		street   string
		city     string
		isInCity string
		midNode  int64
	}
	var blockWays []blockWayMeta

	for {
		v, err := d1.Decode()
		if err == io.EOF {
			break
		} else if err != nil {
			return fmt.Errorf("pass 1: %w", err)
		}

		if elem, ok := v.(*osmpbf.Node); ok {
			pName := elem.Tags["name"]
			place := elem.Tags["place"]
			tourism := elem.Tags["tourism"]
			amenity := elem.Tags["amenity"]
			industrial := elem.Tags["industrial"]

			if (place == "suburb" || place == "neighbourhood" || place == "quarter") && pName != "" {
				suburbNodes = append(suburbNodes, suburbNodeMeta{
					name:     pName,
					city:     elem.Tags["addr:city"],
					isInCity: elem.Tags["is_in:city"],
					pt:       Point{Lat: elem.Lat, Lon: elem.Lon},
				})
			}
			if pName != "" && (tourism != "" || amenity != "" || industrial != "") {
				poiNodes = append(poiNodes, poiNodeMeta{
					name:     pName,
					city:     elem.Tags["addr:city"],
					isInCity: elem.Tags["is_in:city"],
					pt:       Point{Lat: elem.Lat, Lon: elem.Lon},
				})
			}
			continue
		}

		if elem, ok := v.(*osmpbf.Way); ok {
			st := elem.Tags["addr:street"]
			hn := elem.Tags["addr:housenumber"]
			hw := elem.Tags["highway"]
			name := elem.Tags["name"]
			landuse := elem.Tags["landuse"]
			place := elem.Tags["place"]
			tourism := elem.Tags["tourism"]
			amenity := elem.Tags["amenity"]
			industrial := elem.Tags["industrial"]
			blockVal := elem.Tags["addr:block"]
			if blockVal == "" {
				blockVal = elem.Tags["building:block"]
			}

			if len(elem.NodeIDs) == 0 {
				continue
			}

			city := elem.Tags["addr:city"]
			isIn := elem.Tags["is_in:city"]
			if isIn == "" {
				isIn = elem.Tags["is_in:town"]
			}
			if isIn == "" {
				isIn = elem.Tags["is_in:municipality"]
			}

			mid := elem.NodeIDs[len(elem.NodeIDs)/2]

			if hn != "" {
				neededNodes[mid] = true
				addrWays = append(addrWays, wayAddr{
					street:   st,
					houseNum: hn,
					city:     city,
					midNode:  mid,
				})
			}

			if hw != "" && name != "" {
				for _, nid := range elem.NodeIDs {
					neededNodes[nid] = true
				}
				streetWays = append(streetWays, wayStreetMeta{
					street:   name,
					city:     city,
					isInCity: isIn,
					nodeIDs:  elem.NodeIDs,
				})
			}

			if (place == "suburb" || place == "neighbourhood" || place == "quarter") && name != "" {
				for _, nid := range elem.NodeIDs {
					neededNodes[nid] = true
				}
				suburbWays = append(suburbWays, suburbMeta{
					name:     name,
					city:     city,
					isInCity: isIn,
					nodeIDs:  elem.NodeIDs,
				})
			}

			if name != "" && (tourism != "" || amenity != "" || industrial != "") {
				for _, nid := range elem.NodeIDs {
					neededNodes[nid] = true
				}
				poiWays = append(poiWays, poiMeta{
					name:     name,
					city:     city,
					isInCity: isIn,
					nodeIDs:  elem.NodeIDs,
				})
			}

			if landuse == "residential" {
				for _, nid := range elem.NodeIDs {
					neededNodes[nid] = true
				}
				residentialWays = append(residentialWays, residentialMeta{
					city:     city,
					isInCity: isIn,
					nodeIDs:  elem.NodeIDs,
				})
			}

			if blockVal != "" {
				neededNodes[mid] = true
				blockWays = append(blockWays, blockWayMeta{
					block:    cleanText(blockVal),
					street:   st,
					city:     city,
					isInCity: isIn,
					midNode:  mid,
				})
			}
		}
	}
	f1.Close()

	// Pass 2: Node resolution
	f2, err := os.Open(pbfPath)
	if err != nil {
		return fmt.Errorf("open PBF pass 2: %w", err)
	}
	d2 := osmpbf.NewDecoder(f2)
	_ = d2.Start(runtime.GOMAXPROCS(0))

	nodeCoords := make(map[int64]Point, len(neededNodes))
	exactAddresses := make(map[string]Point, 1500000)
	streetNumbers := make(map[string][]numberedPoint, 300000)
	villageNumbers := make(map[string]Point, 500000)
	villageNumberSeries := make(map[string][]numberedPoint, 50000)

	addPoint := func(locCounty, city, street, houseNum string, pt Point) {
		normCities := getCandidateCities(city)
		normN, numVal := parseNumber(houseNum)

		if street != "" {
			streetVars := normalizeStreetVariants(street)
			for _, nc := range normCities {
				for _, ns := range streetVars {
					key := locCounty + "|" + nc + "|" + ns + "|" + normN
					exactAddresses[key] = pt

					if numVal > 0 {
						stKey := locCounty + "|" + nc + "|" + ns
						streetNumbers[stKey] = append(streetNumbers[stKey], numberedPoint{
							num: numVal,
							pt:  pt,
						})
					}
				}
			}
		}

		for _, nc := range normCities {
			if _, isMajor := majorMunicipalities[nc]; !isMajor && nc != "bucuresti" {
				vKey := locCounty + "|" + nc + "|" + normN
				if _, exists := villageNumbers[vKey]; !exists {
					villageNumbers[vKey] = pt
				}
				if numVal > 0 {
					sKey := locCounty + "|" + nc
					villageNumberSeries[sKey] = append(villageNumberSeries[sKey], numberedPoint{
						num: numVal,
						pt:  pt,
					})
				}
			}
		}
	}

	type nodeAddr struct {
		street   string
		houseNum string
		city     string
		pt       Point
	}
	var addrNodes []nodeAddr

	for {
		v, err := d2.Decode()
		if err == io.EOF {
			break
		} else if err != nil {
			return fmt.Errorf("pass 2: %w", err)
		}

		if n, ok := v.(*osmpbf.Node); ok {
			pt := Point{Lat: n.Lat, Lon: n.Lon}
			if neededNodes[n.ID] {
				nodeCoords[n.ID] = pt
			}

			st := n.Tags["addr:street"]
			hn := n.Tags["addr:housenumber"]
			city := n.Tags["addr:city"]

			if hn != "" {
				addrNodes = append(addrNodes, nodeAddr{
					street:   st,
					houseNum: hn,
					city:     city,
					pt:       pt,
				})
			}
		}
	}
	f2.Close()

	// Build street polylines and index streetByName
	type StreetSegmentMeta struct {
		street   string
		city     string
		isInCity string
		county   string
		pt       Point
	}
	streetByName := make(map[string][]StreetSegmentMeta, 150000)
	streetPolylines := make(map[string]*StreetPolyline, 350000)
	villageRoads := make(map[string]*StreetPolyline, 50000)

	for _, sw := range streetWays {
		var pts []Point
		for _, nid := range sw.nodeIDs {
			if pt, ok := nodeCoords[nid]; ok {
				pts = append(pts, pt)
			}
		}
		if len(pts) < 2 {
			continue
		}

		firstPt := pts[0]
		nearestCounty := cl.FindCounty(firstPt)
		if nearestCounty == "" {
			nearestCounty = cleanText(grid.FindNearest(firstPt.Lat, firstPt.Lon).County)
		}
		nearestLoc := grid.FindNearestInCounty(firstPt.Lat, firstPt.Lon, nearestCounty)

		var candidateCities []string
		if sw.city != "" {
			candidateCities = append(candidateCities, getCandidateCities(sw.city)...)
		}
		if sw.isInCity != "" {
			candidateCities = append(candidateCities, getCandidateCities(sw.isInCity)...)
		}
		candidateCities = append(candidateCities, getCandidateCities(nearestLoc.Name)...)

		for _, nb := range grid.FindNearby(firstPt.Lat, firstPt.Lon, 7500.0) {
			if cleanText(nb.County) == nearestCounty {
				candidateCities = append(candidateCities, getCandidateCities(nb.Name)...)
			}
		}

		for muniName, muniPt := range majorMunicipalities {
			if distanceMeters(firstPt, muniPt) <= 10000.0 {
				candidateCities = append(candidateCities, muniName)
			}
		}
		if nearestCounty == "bucuresti" {
			candidateCities = append(candidateCities, "bucuresti")
		}

		cityMap := make(map[string]bool)
		var uniqueCities []string
		for _, c := range candidateCities {
			if !cityMap[c] && c != "" {
				cityMap[c] = true
				uniqueCities = append(uniqueCities, c)
			}
		}

		streetVars := normalizeStreetVariants(sw.street)
		for _, nc := range uniqueCities {
			for _, ns := range streetVars {
				stKey := nearestCounty + "|" + nc + "|" + ns
				sp, exists := streetPolylines[stKey]
				if !exists {
					streetPolylines[stKey] = &StreetPolyline{Points: pts}
				} else {
					sp.Points = append(sp.Points, pts...)
				}
			}

			if _, isMajor := majorMunicipalities[nc]; !isMajor && nc != "bucuresti" {
				vKey := nearestCounty + "|" + nc
				vr, exists := villageRoads[vKey]
				if !exists {
					villageRoads[vKey] = &StreetPolyline{Points: pts}
				} else {
					vr.Points = append(vr.Points, pts...)
				}
			}
		}

		cSt := cleanText(sw.street)
		streetByName[cSt] = append(streetByName[cSt], StreetSegmentMeta{
			street:   cSt,
			city:     sw.city,
			isInCity: sw.isInCity,
			county:   nearestCounty,
			pt:       firstPt,
		})
	}

	// Resolve Address Points with Topological Inheritance
	resolveAddressPoint := func(st, hn, city string, pt Point) {
		locCounty := cl.FindCounty(pt)
		if locCounty == "" {
			locCounty = cleanText(grid.FindNearest(pt.Lat, pt.Lon).County)
		}

		if locCounty == "bucuresti" {
			city = "bucuresti"
		} else if city == "" && st != "" {
			cSt := cleanText(st)
			if segs, ok := streetByName[cSt]; ok {
				var bestSeg *StreetSegmentMeta
				minD := 1000.0
				for i := range segs {
					if segs[i].county != locCounty {
						continue
					}
					d := distanceMeters(pt, segs[i].pt)
					if d < minD {
						minD = d
						bestSeg = &segs[i]
					}
				}
				if bestSeg != nil {
					if bestSeg.city != "" {
						city = bestSeg.city
					} else if bestSeg.isInCity != "" {
						city = bestSeg.isInCity
					}
				}
			}
		}
		if city == "" {
			loc := grid.FindNearestInCounty(pt.Lat, pt.Lon, locCounty)
			city = loc.Name
		}
		addPoint(locCounty, city, st, hn, pt)
	}

	for _, an := range addrNodes {
		resolveAddressPoint(an.street, an.houseNum, an.city, an.pt)
	}
	for _, w := range addrWays {
		if pt, ok := nodeCoords[w.midNode]; ok {
			resolveAddressPoint(w.street, w.houseNum, w.city, pt)
		}
	}

	for stKey, list := range streetNumbers {
		sort.Slice(list, func(i, j int) bool { return list[i].num < list[j].num })
		streetNumbers[stKey] = list
	}
	for vKey, list := range villageNumberSeries {
		sort.Slice(list, func(i, j int) bool { return list[i].num < list[j].num })
		villageNumberSeries[vKey] = list
	}

	// Finalize cumulative distances and street orientation
	for stKey, sp := range streetPolylines {
		if len(sp.Points) < 2 {
			continue
		}
		cumDists := make([]float64, len(sp.Points))
		var totalDist float64
		for i := 1; i < len(sp.Points); i++ {
			totalDist += distanceMeters(sp.Points[i-1], sp.Points[i])
			cumDists[i] = totalDist
		}
		sp.CumDists = cumDists
		sp.Length = totalDist

		if list, ok := streetNumbers[stKey]; ok && len(list) > 0 {
			sp.MinNum = list[0].num
			sp.MaxNum = list[len(list)-1].num

			if len(list) >= 2 && len(sp.Points) >= 2 {
				dStartToLow := distanceMeters(sp.Points[0], list[0].pt)
				dEndToLow := distanceMeters(sp.Points[len(sp.Points)-1], list[0].pt)
				if dEndToLow < dStartToLow {
					for i, j := 0, len(sp.Points)-1; i < j; i, j = i+1, j-1 {
						sp.Points[i], sp.Points[j] = sp.Points[j], sp.Points[i]
					}
					var revDist float64
					cumDists[0] = 0
					for i := 1; i < len(sp.Points); i++ {
						revDist += distanceMeters(sp.Points[i-1], sp.Points[i])
						cumDists[i] = revDist
					}
					sp.CumDists = cumDists
				}
			}
		}
	}

	type cityStreetRef struct {
		rawName string
		tokens  []string
		sp      *StreetPolyline
	}
	cityStreets := make(map[string][]cityStreetRef, 50000)
	for stKey, sp := range streetPolylines {
		parts := strings.Split(stKey, "|")
		if len(parts) == 3 {
			cty := parts[0]
			cName := parts[1]
			sName := parts[2]
			toks := getDistinctiveTokens(sName)
			if len(toks) > 0 {
				cityKey := cty + "|" + cName
				cityStreets[cityKey] = append(cityStreets[cityKey], cityStreetRef{
					rawName: sName,
					tokens:  toks,
					sp:      sp,
				})
			}
		}
	}

	for vKey, vr := range villageRoads {
		if len(vr.Points) < 2 {
			continue
		}
		cumDists := make([]float64, len(vr.Points))
		var totalDist float64
		for i := 1; i < len(vr.Points); i++ {
			totalDist += distanceMeters(vr.Points[i-1], vr.Points[i])
			cumDists[i] = totalDist
		}
		vr.CumDists = cumDists
		vr.Length = totalDist
		villageRoads[vKey] = vr
	}

	// Suburbs / Neighborhoods
	neighborhoodMap := make(map[string]Point, 5000)
	for _, sn := range suburbNodes {
		cleanName := cleanText(sn.name)
		var cCities []string
		if sn.city != "" {
			cCities = append(cCities, getCandidateCities(sn.city)...)
		}
		if sn.isInCity != "" {
			cCities = append(cCities, getCandidateCities(sn.isInCity)...)
		}
		locCounty := cl.FindCounty(sn.pt)
		if locCounty == "" {
			locCounty = cleanText(grid.FindNearest(sn.pt.Lat, sn.pt.Lon).County)
		}
		loc := grid.FindNearestInCounty(sn.pt.Lat, sn.pt.Lon, locCounty)
		cCities = append(cCities, getCandidateCities(loc.Name)...)
		if locCounty == "bucuresti" {
			cCities = append(cCities, "bucuresti")
		}
		for _, nc := range cCities {
			k := locCounty + "|" + nc + "|" + cleanName
			neighborhoodMap[k] = sn.pt
		}
	}

	for _, sw := range suburbWays {
		var sumLat, sumLon, count float64
		for _, nid := range sw.nodeIDs {
			if pt, ok := nodeCoords[nid]; ok {
				sumLat += pt.Lat
				sumLon += pt.Lon
				count++
			}
		}
		if count == 0 {
			continue
		}
		centroid := Point{Lat: sumLat / count, Lon: sumLon / count}
		cleanName := cleanText(sw.name)

		var cCities []string
		if sw.city != "" {
			cCities = append(cCities, getCandidateCities(sw.city)...)
		}
		if sw.isInCity != "" {
			cCities = append(cCities, getCandidateCities(sw.isInCity)...)
		}
		locCounty := cl.FindCounty(centroid)
		if locCounty == "" {
			locCounty = cleanText(grid.FindNearest(centroid.Lat, centroid.Lon).County)
		}
		loc := grid.FindNearestInCounty(centroid.Lat, centroid.Lon, locCounty)
		cCities = append(cCities, getCandidateCities(loc.Name)...)

		for muniName, muniPt := range majorMunicipalities {
			if distanceMeters(centroid, muniPt) <= 12000.0 {
				cCities = append(cCities, muniName)
			}
		}
		if locCounty == "bucuresti" {
			cCities = append(cCities, "bucuresti")
		}

		for _, nc := range cCities {
			k := locCounty + "|" + nc + "|" + cleanName
			if _, exists := neighborhoodMap[k]; !exists {
				neighborhoodMap[k] = centroid
			}
		}
	}

	villageResidentialCentroid := make(map[string]Point, 30000)
	for _, rw := range residentialWays {
		var sumLat, sumLon, count float64
		for _, nid := range rw.nodeIDs {
			if pt, ok := nodeCoords[nid]; ok {
				sumLat += pt.Lat
				sumLon += pt.Lon
				count++
			}
		}
		if count == 0 {
			continue
		}
		centroid := Point{Lat: sumLat / count, Lon: sumLon / count}
		locCounty := cl.FindCounty(centroid)
		if locCounty == "" {
			locCounty = cleanText(grid.FindNearest(centroid.Lat, centroid.Lon).County)
		}
		loc := grid.FindNearestInCounty(centroid.Lat, centroid.Lon, locCounty)
		for _, nc := range getCandidateCities(loc.Name) {
			if _, isMajor := majorMunicipalities[nc]; !isMajor && nc != "bucuresti" {
				vKey := locCounty + "|" + nc
				if _, exists := villageResidentialCentroid[vKey]; !exists {
					villageResidentialCentroid[vKey] = centroid
				}
			}
		}
	}

	blockBuildings := make(map[string]Point, 50000)
	for _, bw := range blockWays {
		if pt, ok := nodeCoords[bw.midNode]; ok {
			var cCities []string
			if bw.city != "" {
				cCities = append(cCities, getCandidateCities(bw.city)...)
			}
			if bw.isInCity != "" {
				cCities = append(cCities, getCandidateCities(bw.isInCity)...)
			}
			locCounty := cl.FindCounty(pt)
			if locCounty == "" {
				locCounty = cleanText(grid.FindNearest(pt.Lat, pt.Lon).County)
			}
			loc := grid.FindNearestInCounty(pt.Lat, pt.Lon, locCounty)
			cCities = append(cCities, getCandidateCities(loc.Name)...)

			for muniName, muniPt := range majorMunicipalities {
				if distanceMeters(pt, muniPt) <= 7000.0 {
					cCities = append(cCities, muniName)
				}
			}
			if locCounty == "bucuresti" {
				cCities = append(cCities, "bucuresti")
			}

			cleanSt := cleanText(bw.street)
			for _, nc := range cCities {
				if cleanSt != "" {
					streetVars := normalizeStreetVariants(cleanSt)
					for _, ns := range streetVars {
						blockBuildings[locCounty+"|"+nc+"|"+ns+"|"+bw.block] = pt
					}
				}
				for nKey, nPt := range neighborhoodMap {
					parts := strings.Split(nKey, "|")
					if len(parts) == 3 && parts[0] == locCounty && parts[1] == nc {
						if distanceMeters(pt, nPt) <= 800.0 {
							blockBuildings[locCounty+"|"+nc+"|"+parts[2]+"|"+bw.block] = pt
						}
					}
				}
				if _, isMajor := majorMunicipalities[nc]; !isMajor && nc != "bucuresti" {
					cityBlockKey := locCounty + "|" + nc + "|" + bw.block
					if _, exists := blockBuildings[cityBlockKey]; !exists {
						blockBuildings[cityBlockKey] = pt
					}
				}
			}
		}
	}

	type poiLandmark struct {
		name string
		pt   Point
	}
	poiMap := make(map[string]poiLandmark, 30000)
	addPOI := func(rawName string, pt Point, explicitCity, explicitIsIn string) {
		clean := cleanText(rawName)
		if clean == "" || len(clean) < 3 {
			return
		}
		locCounty := cl.FindCounty(pt)
		if locCounty == "" {
			locCounty = cleanText(grid.FindNearest(pt.Lat, pt.Lon).County)
		}
		loc := grid.FindNearestInCounty(pt.Lat, pt.Lon, locCounty)
		var cCities []string
		if explicitCity != "" {
			cCities = append(cCities, getCandidateCities(explicitCity)...)
		}
		if explicitIsIn != "" {
			cCities = append(cCities, getCandidateCities(explicitIsIn)...)
		}
		cCities = append(cCities, getCandidateCities(loc.Name)...)
		if locCounty == "bucuresti" {
			cCities = append(cCities, "bucuresti")
		}

		poiObj := poiLandmark{name: rawName, pt: pt}
		poiMap[locCounty+"|"+clean] = poiObj
		for _, nc := range cCities {
			poiMap[locCounty+"|"+nc+"|"+clean] = poiObj
		}
	}

	for _, pn := range poiNodes {
		addPOI(pn.name, pn.pt, pn.city, pn.isInCity)
	}
	for _, pw := range poiWays {
		var sumLat, sumLon, count float64
		for _, nid := range pw.nodeIDs {
			if pt, ok := nodeCoords[nid]; ok {
				sumLat += pt.Lat
				sumLon += pt.Lon
				count++
			}
		}
		if count > 0 {
			addPOI(pw.name, Point{Lat: sumLat / count, Lon: sumLon / count}, pw.city, pw.isInCity)
		}
	}

	villageCenterMap := make(map[string]Point, 20000)
	for _, l := range locs {
		locCounty := cleanText(l.County)
		pt := Point{Lat: l.Lat, Lon: l.Lon}
		for _, nc := range getCandidateCities(l.Name) {
			k := locCounty + "|" + nc
			if _, exists := villageCenterMap[k]; !exists {
				villageCenterMap[k] = pt
			}
		}
	}

	fmt.Printf("✅ OSM Multi-Tier Index Ready in %v\n", time.Since(tOsm).Round(time.Millisecond))
	fmt.Printf("   • Exact street addresses:        %d\n", len(exactAddresses))
	fmt.Printf("   • Streets with number series:    %d\n", len(streetNumbers))
	fmt.Printf("   • Rural village house numbers:   %d\n", len(villageNumbers))
	fmt.Printf("   • Street polylines loaded:       %d\n", len(streetPolylines))
	fmt.Printf("   • Neighborhoods/Suburbs indexed: %d\n", len(neighborhoodMap))
	fmt.Printf("   • Village residential centroids: %d\n", len(villageResidentialCentroid))
	fmt.Printf("   • Block buildings indexed:       %d\n", len(blockBuildings))
	fmt.Printf("   • POI / Landmarks indexed:       %d\n", len(poiMap))

	// Step 2: Query Nationwide max house numbers from DB
	fmt.Println("📥 Loading nationwide max house numbers per street from DB...")
	tMax := time.Now()
	maxRows, err := pool.Query(ctx, `
		SELECT judet, localitate, strada, MAX(NULLIF(regexp_replace(numar_strada, '[^0-9]', '', 'g'), '')::int)
		FROM public.companies
		WHERE strada != '' AND numar_strada ~ '[0-9]'
		GROUP BY judet, localitate, strada;
	`)
	if err != nil {
		return fmt.Errorf("query max street numbers: %w", err)
	}
	defer maxRows.Close()

	onrcMaxNumbers := make(map[string]float64, 300000)
	for maxRows.Next() {
		var j, l, s string
		var maxN *int
		if err := maxRows.Scan(&j, &l, &s, &maxN); err == nil && maxN != nil && *maxN > 0 {
			fVal := float64(*maxN)
			cty := cleanText(j)
			for _, nc := range getCandidateCities(l) {
				for _, ns := range normalizeStreetVariants(s) {
					k := cty + "|" + nc + "|" + ns
					if fVal > onrcMaxNumbers[k] {
						onrcMaxNumbers[k] = fVal
					}
				}
			}
		}
	}
	maxRows.Close()
	fmt.Printf("✅ Loaded nationwide street max numbers (%d indexed) in %v\n", len(onrcMaxNumbers), time.Since(tMax).Round(time.Millisecond))

	// Step 3: Load Target Companies
	fmt.Println("📥 Loading target companies from DB...")
	tDb := time.Now()
	targetCUIs := make(map[int64]bool, 500000)

	if fStaging, err := os.Open(resolvePath("data/geocoding_results_staging.csv")); err == nil {
		sc := bufio.NewScanner(fStaging)
		sc.Scan() // skip header
		for sc.Scan() {
			line := sc.Text()
			idx := strings.Index(line, ",")
			if idx > 0 {
				if cui, err := strconv.ParseInt(line[:idx], 10, 64); err == nil {
					targetCUIs[cui] = true
				}
			}
		}
		fStaging.Close()
		fmt.Printf("   • Loaded %d CUIs from staging file\n", len(targetCUIs))
	}

	fmt.Println("   • Auditing all DB coordinates to catch any pre-existing county outliers...")
	coordRows, err := pool.Query(ctx, `SELECT cui, judet, latitude, longitude FROM public.companies WHERE latitude != 0 AND longitude != 0;`)
	if err == nil {
		outlierExtra := 0
		for coordRows.Next() {
			var cui int64
			var jud string
			var latM, lonM int
			if err := coordRows.Scan(&cui, &jud, &latM, &lonM); err == nil {
				pt := Point{Lat: float64(latM) / 1e6, Lon: float64(lonM) / 1e6}
				if !isInsideCountyBounds(pt, jud) {
					if !targetCUIs[cui] {
						targetCUIs[cui] = true
						outlierExtra++
					}
				}
			}
		}
		coordRows.Close()
		if outlierExtra > 0 {
			fmt.Printf("   • Added %d additional pre-existing outlier companies (Total targets: %d)\n", outlierExtra, len(targetCUIs))
		}
	}

	uniriiRows, err := pool.Query(ctx, `SELECT cui FROM public.companies WHERE latitude = 44426767 AND longitude = 26102538 AND COALESCE(strada, '') != '';`)
	if err == nil {
		uniriiExtra := 0
		for uniriiRows.Next() {
			var cui int64
			if err := uniriiRows.Scan(&cui); err == nil {
				if !targetCUIs[cui] {
					targetCUIs[cui] = true
					uniriiExtra++
				}
			}
		}
		uniriiRows.Close()
		if uniriiExtra > 0 {
			fmt.Printf("   • Added %d companies from Piata Unirii with streets (Total targets: %d)\n", uniriiExtra, len(targetCUIs))
		}
	}

	if len(targetCUIs) == 0 && !all {
		fmt.Println("   • Querying unlocated companies (latitude=0 OR longitude=0)...")
		unlocRows, err := pool.Query(ctx, `SELECT cui FROM public.companies WHERE latitude = 0 OR longitude = 0;`)
		if err == nil {
			unlocExtra := 0
			for unlocRows.Next() {
				var cui int64
				if err := unlocRows.Scan(&cui); err == nil {
					targetCUIs[cui] = true
					unlocExtra++
				}
			}
			unlocRows.Close()
			if unlocExtra > 0 {
				fmt.Printf("   • Added %d unlocated companies (Total targets: %d)\n", unlocExtra, len(targetCUIs))
			}
		}
	}

	type CompanyRow struct {
		CUI       int64
		Denumire  string
		Judet     string
		Loc       string
		Strada    string
		Numar     string
		Adresa    string
		CodPostal string
		Sector    *int16
	}
	var companies []CompanyRow
	var lastCUI int64

	for {
		bRows, err := pool.Query(ctx, `
			SELECT cui, denumire, judet, localitate, COALESCE(strada, ''), COALESCE(numar_strada, ''), COALESCE(adresa_completa, ''), COALESCE(cod_postal, ''), sector
			FROM public.companies
			WHERE cui > $1
			ORDER BY cui ASC
			LIMIT 100000;
		`, lastCUI)
		if err != nil {
			return fmt.Errorf("query target companies: %w", err)
		}

		batchCount := 0
		for bRows.Next() {
			var c CompanyRow
			_ = bRows.Scan(&c.CUI, &c.Denumire, &c.Judet, &c.Loc, &c.Strada, &c.Numar, &c.Adresa, &c.CodPostal, &c.Sector)
			if all || targetCUIs[c.CUI] {
				companies = append(companies, c)
				if limit > 0 && int64(len(companies)) >= limit {
					bRows.Close()
					break
				}
			}
			lastCUI = c.CUI
			batchCount++
		}
		bRows.Close()
		if (limit > 0 && int64(len(companies)) >= limit) || batchCount < 100000 {
			break
		}
	}
	fmt.Printf("✅ Loaded %d target companies from DB in %v\n", len(companies), time.Since(tDb).Round(time.Millisecond))

	// Step 4: Load column 17 from od_firme.csv
	fmt.Println("📥 Loading raw column 17 (ADR_COMPLETARE) from od_firme.csv...")
	tAdr := time.Now()
	adrComplMap := make(map[int64]string, 600000)
	fCsv, errCsv := os.Open(resolvePath("data/raw_data/09_2026/od_firme.csv"))
	if errCsv == nil {
		rCsv := bufio.NewReaderSize(fCsv, 64*1024)
		for {
			line, err := rCsv.ReadString('\n')
			if len(line) > 0 {
				parts := strings.Split(line, "^")
				if len(parts) > 17 {
					extra := strings.TrimSpace(parts[17])
					if extra != "" {
						c, err := strconv.ParseInt(parts[1], 10, 64)
						if err == nil {
							adrComplMap[c] = extra
						}
					}
				}
			}
			if err != nil {
				break
			}
		}
		fCsv.Close()
		fmt.Printf("✅ Loaded %d ADR_COMPLETARE entries in %v\n", len(adrComplMap), time.Since(tAdr).Round(time.Millisecond))
	} else {
		fmt.Printf("⚠️ Could not open od_firme.csv: %v\n", errCsv)
	}

	// Step 5: Load strazi_rezolvate.csv
	fmt.Println("📥 Loading resolved streets and landmarks from data/strazi_rezolvate.csv...")
	tStraz := time.Now()
	type ResolvedStreetPoint struct {
		pt    Point
		sursa string
		zip   string
	}
	resolvedStreetsMap := make(map[string]ResolvedStreetPoint, 150000)
	fStrazi, errStrazi := os.Open(resolvePath("data/strazi_rezolvate.csv"))
	if errStrazi == nil {
		rSt := csv.NewReader(fStrazi)
		_, _ = rSt.Read() // skip header
		for {
			rec, err := rSt.Read()
			if err != nil {
				break
			}
			if len(rec) >= 8 {
				cJud := cleanText(rec[1])
				cLoc := cleanText(rec[2])
				cStr := cleanText(rec[3])
				lat, _ := strconv.ParseFloat(rec[5], 64)
				lon, _ := strconv.ParseFloat(rec[6], 64)
				if lat != 0 && lon != 0 {
					rsp := ResolvedStreetPoint{
						pt:    Point{Lat: lat, Lon: lon},
						sursa: rec[7],
						zip:   rec[4],
					}
					resolvedStreetsMap[cJud+"|"+cLoc+"|"+cStr] = rsp
					for _, candC := range getCandidateCities(rec[2]) {
						resolvedStreetsMap[cJud+"|"+candC+"|"+cStr] = rsp
					}
					for _, sVar := range normalizeStreetVariants(rec[3]) {
						resolvedStreetsMap[cJud+"|"+cLoc+"|"+sVar] = rsp
						for _, candC := range getCandidateCities(rec[2]) {
							resolvedStreetsMap[cJud+"|"+candC+"|"+sVar] = rsp
						}
					}
				}
			}
		}
		fStrazi.Close()
		fmt.Printf("✅ Loaded resolved streets & landmarks (%d indexed) in %v\n", len(resolvedStreetsMap), time.Since(tStraz).Round(time.Millisecond))
	} else {
		fmt.Printf("⚠️ Could not open strazi_rezolvate.csv: %v\n", errStrazi)
	}

	// Hierarchical Matcher
	geocodeHighPrecision := func(cui int64, county, city, street, number, adresaCompleta string) (MatchDetail, bool) {
		cty := cleanText(county)
		cleanStreet, cleanNumber := extractEmbeddedNumber(street, number)

		extra := adrComplMap[cui]
		if cleanStreet == "" && extra != "" {
			stFromExtra, numFromExtra := extractEmbeddedNumber(extra, cleanNumber)
			cleanStreet = stFromExtra
			if cleanNumber == "" && numFromExtra != "" {
				cleanNumber = numFromExtra
			}
		}

		candidateCities := getCandidateCities(city)
		normN, targetNum := parseNumber(cleanNumber)
		streetVariants := normalizeStreetVariants(cleanStreet)
		hasStreet := len(streetVariants) > 0

		blockNum := extractBlock(cleanStreet, cleanNumber, adresaCompleta)
		zoneName, isZone := extractZone(cleanStreet)
		if !isZone && extra != "" {
			zExtra, isZExtra := extractZone(extra)
			if isZExtra {
				zoneName = zExtra
				isZone = true
			}
		}

		checkPOIMatch := func(qStr string) (MatchDetail, bool) {
			cleanQ := cleanText(qStr)
			if cleanQ == "" || len(cleanQ) < 3 {
				return MatchDetail{}, false
			}
			qVariants := []string{cleanQ}
			poiPrefixes := []string{
				"complexul turistic ", "complex turistic ", "complex ",
				"tabara de copii ", "tabara ", "cabana ",
				"parcul industrial ", "parc industrial ",
				"zona industriala ", "zona comerciala ",
			}
			for _, p := range poiPrefixes {
				if strings.HasPrefix(cleanQ, p) {
					stripped := strings.TrimPrefix(cleanQ, p)
					if len(stripped) > 2 {
						qVariants = append(qVariants, stripped)
						for _, p2 := range poiPrefixes {
							if strings.HasPrefix(stripped, p2) {
								s2 := strings.TrimPrefix(stripped, p2)
								if len(s2) > 2 {
									qVariants = append(qVariants, s2)
								}
							}
						}
					}
				}
			}

			for _, qv := range qVariants {
				for _, nc := range candidateCities {
					if poi, ok := poiMap[cty+"|"+nc+"|"+qv]; ok && isInsideCountyBounds(poi.pt, county) {
						return MatchDetail{
							Status:      "OSM_LANDMARK_POI",
							Point:       poi.pt,
							Description: fmt.Sprintf("Punct de reper / complex turistic identificat în OSM: %s (%s)", poi.name, nc),
						}, true
					}
				}
				if poi, ok := poiMap[cty+"|"+qv]; ok && isInsideCountyBounds(poi.pt, county) {
					return MatchDetail{
						Status:      "OSM_LANDMARK_POI",
						Point:       poi.pt,
						Description: fmt.Sprintf("Punct de reper / complex identificat în județul %s: %s", county, poi.name),
					}, true
				}
			}
			return MatchDetail{}, false
		}

		if hasStreet {
			if poiMatch, ok := checkPOIMatch(cleanStreet); ok {
				return poiMatch, true
			}
		}
		if extra != "" {
			if poiMatch, ok := checkPOIMatch(extra); ok {
				return poiMatch, true
			}
		}

		// Priority 1: Exact House Number on Street (OSM_ROOFTOP_EXACT)
		if hasStreet {
			for _, nc := range candidateCities {
				for _, ns := range streetVariants {
					key := cty + "|" + nc + "|" + ns + "|" + normN
					if pt, ok := exactAddresses[key]; ok && isInsideCountyBounds(pt, county) {
						return MatchDetail{
							Status:      "OSM_ROOFTOP_EXACT",
							Point:       pt,
							Description: fmt.Sprintf("Clădire exactă la adresa: %s %s, %s", ns, cleanNumber, nc),
						}, true
					}
				}
			}
		}

		// Priority 2: Rural Village Rooftop
		isVillageOrNoStreet := !hasStreet
		if hasStreet {
			for _, nc := range candidateCities {
				for _, ns := range streetVariants {
					if ns == nc {
						isVillageOrNoStreet = true
						break
					}
				}
			}
		}

		if isVillageOrNoStreet {
			for _, nc := range candidateCities {
				vKey := cty + "|" + nc + "|" + normN
				if pt, ok := villageNumbers[vKey]; ok && isInsideCountyBounds(pt, county) {
					return MatchDetail{
						Status:      "OSM_VILLAGE_ROOFTOP",
						Point:       pt,
						Description: fmt.Sprintf("Casă exactă pe număr în satul %s, nr. %s", nc, cleanNumber),
					}, true
				}
			}

			if targetNum > 0 {
				for _, nc := range candidateCities {
					list, ok := villageNumberSeries[cty+"|"+nc]
					if !ok || len(list) < 2 {
						continue
					}
					var lower, upper *numberedPoint
					for i := range list {
						if list[i].num < targetNum {
							lower = &list[i]
						} else if list[i].num > targetNum && upper == nil {
							upper = &list[i]
							break
						}
					}
					if lower != nil && upper != nil && upper.num > lower.num {
						if upper.num-lower.num <= 40 {
							t := (targetNum - lower.num) / (upper.num - lower.num)
							interpPt := Point{
								Lat: lower.pt.Lat + t*(upper.pt.Lat-lower.pt.Lat),
								Lon: lower.pt.Lon + t*(upper.pt.Lon-lower.pt.Lon),
							}
							if isInsideCountyBounds(interpPt, county) {
								return MatchDetail{
									Status:      "OSM_INTERPOLATED_NUMBERS",
									Point:       interpPt,
									Description: fmt.Sprintf("Interpolat între casele reale din sat nr. %.0f și nr. %.0f în %s", lower.num, upper.num, nc),
								}, true
							}
						}
					}
				}
			}

			if targetNum > 0 {
				for _, nc := range candidateCities {
					list, ok := villageNumberSeries[cty+"|"+nc]
					if !ok || len(list) == 0 {
						continue
					}
					var closestPoint Point
					minDiff := 1e9
					closestNum := 0.0
					for _, np := range list {
						diff := math.Abs(np.num - targetNum)
						if diff < minDiff {
							minDiff = diff
							closestPoint = np.pt
							closestNum = np.num
						}
					}
					if minDiff <= 4 && closestPoint.Lat != 0 && isInsideCountyBounds(closestPoint, county) {
						return MatchDetail{
							Status:      "OSM_NEAREST_HOUSE_NUM",
							Point:       closestPoint,
							Description: fmt.Sprintf("Poziționat la casa nr. %.0f cea mai apropiată în satul %s (diferență doar de %.0f numere)", closestNum, nc, minDiff),
						}, true
					}
				}
			}
		}

		// Priority 3: Interpolation Between House Numbers
		if hasStreet && targetNum > 0 {
			for _, nc := range candidateCities {
				for _, ns := range streetVariants {
					stKey := cty + "|" + nc + "|" + ns
					list, ok := streetNumbers[stKey]
					if !ok || len(list) < 2 {
						continue
					}

					var lower, upper *numberedPoint
					for i := range list {
						if list[i].num < targetNum {
							lower = &list[i]
						} else if list[i].num > targetNum && upper == nil {
							upper = &list[i]
							break
						}
					}

					if lower != nil && upper != nil && upper.num > lower.num {
						if upper.num-lower.num <= 40 {
							t := (targetNum - lower.num) / (upper.num - lower.num)
							interpPt := Point{
								Lat: lower.pt.Lat + t*(upper.pt.Lat-lower.pt.Lat),
								Lon: lower.pt.Lon + t*(upper.pt.Lon-lower.pt.Lon),
							}
							if isInsideCountyBounds(interpPt, county) {
								return MatchDetail{
									Status:      "OSM_INTERPOLATED_NUMBERS",
									Point:       interpPt,
									Description: fmt.Sprintf("Interpolat între clădirile reale nr. %.0f și nr. %.0f pe %s, %s", lower.num, upper.num, ns, nc),
								}, true
							}
						}
					}
				}
			}
		}

		// Priority 4: Nearest House Number on that Street
		if hasStreet && targetNum > 0 {
			for _, nc := range candidateCities {
				for _, ns := range streetVariants {
					stKey := cty + "|" + nc + "|" + ns
					list, ok := streetNumbers[stKey]
					if !ok || len(list) == 0 {
						continue
					}

					var closestPoint Point
					minDiff := 1e9
					closestNum := 0.0

					for _, np := range list {
						diff := math.Abs(np.num - targetNum)
						if diff < minDiff {
							minDiff = diff
							closestPoint = np.pt
							closestNum = np.num
						}
					}

					if (minDiff <= 4 || (targetNum >= 100 && minDiff <= 8)) && closestPoint.Lat != 0 && isInsideCountyBounds(closestPoint, county) {
						return MatchDetail{
							Status:      "OSM_NEAREST_HOUSE_NUM",
							Point:       closestPoint,
							Description: fmt.Sprintf("Poziționat la clădirea nr. %.0f cea mai apropiată pe %s, %s (diferență doar de %.0f numere)", closestNum, ns, nc, minDiff),
						}, true
					}
				}
			}
		}

		// Priority 5: Specific Physical Block
		if hasStreet && blockNum != "" {
			for _, nc := range candidateCities {
				for _, ns := range streetVariants {
					if pt, ok := blockBuildings[cty+"|"+nc+"|"+ns+"|"+blockNum]; ok && isInsideCountyBounds(pt, county) {
						return MatchDetail{
							Status:      "OSM_BLOCK_SEARCH",
							Point:       pt,
							Description: fmt.Sprintf("Blocul %s identificat fizic pe %s, %s", strings.ToUpper(blockNum), ns, nc),
						}, true
					}
				}
			}
		}

		// Priority 6: Proportional Polyline Placement along the Street Curve
		if hasStreet {
			for _, nc := range candidateCities {
				for _, ns := range streetVariants {
					stKey := cty + "|" + nc + "|" + ns
					sp, ok := streetPolylines[stKey]
					if !ok || len(sp.Points) < 2 || sp.Length <= 0 {
						continue
					}

					maxN := sp.MaxNum
					if onrcMax, ok := onrcMaxNumbers[stKey]; ok && onrcMax > maxN {
						maxN = onrcMax
					}
					if targetNum > maxN {
						maxN = targetNum
					}
					if maxN <= 1 {
						maxN = 100
					}

					var t float64
					var desc string
					if targetNum > 0 {
						t = (targetNum - 1) / (maxN - 1)
						if t < 0.05 {
							t = 0.05
						}
						if t > 0.95 {
							t = 0.95
						}
						desc = fmt.Sprintf("Poziționat proporțional pe axul curbat al străzii la %.0f%% din lungime (nr. %.0f din max. %.0f) pe %s, %s", t*100, targetNum, maxN, ns, nc)
					} else {
						t = 0.50
						desc = fmt.Sprintf("Poziționat la mijlocul străzii pe %s, %s (fără număr specificat în acte)", ns, nc)
					}

					pt := sp.InterpolateAtRatio(t)
					if isInsideCountyBounds(pt, county) {
						return MatchDetail{
							Status:      "OSM_STREET_POLYLINE_PROPORTIONAL",
							Point:       pt,
							Description: desc,
						}, true
					}
				}
			}
		}

		// Priority 6B: Street Polyline via City-Scoped Distinctive Token Overlap
		if hasStreet {
			qTokens := getDistinctiveTokens(cleanStreet)
			if len(qTokens) >= 2 {
				for _, nc := range candidateCities {
					refs := cityStreets[cty+"|"+nc]
					var bestSp *StreetPolyline
					var bestName string
					maxRatio := 0.0

					for _, ref := range refs {
						mCount, ratio := computeTokenOverlap(qTokens, ref.tokens)
						if mCount >= 2 && ratio >= 0.66 && ratio > maxRatio {
							maxRatio = ratio
							bestSp = ref.sp
							bestName = ref.rawName
						}
					}

					if bestSp != nil && len(bestSp.Points) >= 2 && bestSp.Length > 0 {
						maxN := bestSp.MaxNum
						if onrcMax, ok := onrcMaxNumbers[cty+"|"+nc+"|"+cleanText(bestName)]; ok && onrcMax > maxN {
							maxN = onrcMax
						}
						if targetNum > maxN {
							maxN = targetNum
						}
						if maxN <= 1 {
							maxN = 100
						}

						var t float64
						var desc string
						if targetNum > 0 {
							t = (targetNum - 1) / (maxN - 1)
							if t < 0.05 {
								t = 0.05
							}
							if t > 0.95 {
								t = 0.95
							}
							desc = fmt.Sprintf("Poziționat proporțional pe strada istorică/echivalentă '%s' (token overlap: %.0f%%) la nr. %.0f în %s", bestName, maxRatio*100, targetNum, nc)
						} else {
							t = 0.50
							desc = fmt.Sprintf("Poziționat la mijlocul străzii istorice/echivalente '%s' (token overlap: %.0f%%) în %s", bestName, maxRatio*100, nc)
						}
						pt := bestSp.InterpolateAtRatio(t)
						if isInsideCountyBounds(pt, county) {
							return MatchDetail{
								Status:      "OSM_STREET_POLYLINE_PROPORTIONAL",
								Point:       pt,
								Description: desc,
							}, true
						}
					}
				}
			}
		}

		// Priority 6C: Check Resolved Streets & Landmarks Database (data/strazi_rezolvate.csv)
		if hasStreet {
			for _, nc := range candidateCities {
				for _, ns := range streetVariants {
					if rsp, ok := resolvedStreetsMap[cty+"|"+nc+"|"+ns]; ok && isInsideCountyBounds(rsp.pt, county) {
						return MatchDetail{
							Status:      "RESOLVED_STREET_DATABASE",
							Point:       rsp.pt,
							Description: fmt.Sprintf("Strada '%s' identificată în %s (%s, jud. %s)", ns, nc, rsp.sursa, cty),
						}, true
					}
				}
			}
		}

		if blockNum != "" {
			for _, nc := range candidateCities {
				if _, isMajor := majorMunicipalities[nc]; !isMajor && nc != "bucuresti" {
					if pt, ok := blockBuildings[cty+"|"+nc+"|"+blockNum]; ok && isInsideCountyBounds(pt, county) {
						return MatchDetail{
							Status:      "OSM_BLOCK_SEARCH",
							Point:       pt,
							Description: fmt.Sprintf("Blocul %s identificat în localitatea %s", strings.ToUpper(blockNum), nc),
						}, true
					}
				}
			}
		}

		if isZone && zoneName != "" {
			for _, nc := range candidateCities {
				if pt, ok := neighborhoodMap[cty+"|"+nc+"|"+zoneName]; ok && isInsideCountyBounds(pt, county) {
					return MatchDetail{
						Status:      "OSM_NEIGHBORHOOD_ZONE",
						Point:       pt,
						Description: fmt.Sprintf("Centroid cartier/zonă '%s' identificat în %s", strings.ToUpper(zoneName), nc),
					}, true
				}
			}
		}

		return MatchDetail{}, false
	}

	// Geocode Target Companies
	fmt.Println("🚀 Processing geocoding pipeline across ALL unresolved target companies...")
	tProc := time.Now()

	type GeocodeResult struct {
		CUI         int32
		Lat         int32
		Lon         int32
		Status      string
		Description string
	}

	results := make([]GeocodeResult, 0, len(companies))
	var resolvedCount int
	var ruralCount, urbanCount int

	for _, c := range companies {
		isUrban := isUrbanLocality(c.Loc)
		match, ok := geocodeHighPrecision(c.CUI, c.Judet, c.Loc, c.Strada, c.Numar, c.Adresa)

		if ok {
			results = append(results, GeocodeResult{
				CUI:         int32(c.CUI),
				Lat:         int32(math.Round(match.Point.Lat * 1e6)),
				Lon:         int32(math.Round(match.Point.Lon * 1e6)),
				Status:      match.Status,
				Description: match.Description,
			})
			resolvedCount++
			if isUrban {
				urbanCount++
			} else {
				ruralCount++
			}
		} else {
			if !isUrban {
				candCities := getCandidateCities(c.Loc)
				cty := cleanText(c.Judet)
				foundVCenter := false
				var fallbackPt Point

				for _, nc := range candCities {
					if pt, ok := villageCenterMap[cty+"|"+nc]; ok && isInsideCountyBounds(pt, c.Judet) {
						fallbackPt = pt
						foundVCenter = true
						break
					}
				}

				if !foundVCenter && c.CodPostal != "" {
					cleanZip := strings.TrimSpace(c.CodPostal)
					if pt, ok := zipMap[cleanZip]; ok && isInsideCountyBounds(pt, c.Judet) {
						fallbackPt = pt
						foundVCenter = true
					}
				}

				if !foundVCenter {
					fields := strings.FieldsFunc(c.Loc, func(r rune) bool {
						return r == ',' || r == ';' || r == '-' || r == '(' || r == ')'
					})
					for _, f := range fields {
						vName := cleanText(f)
						if vName != "" {
							for _, pref := range []string{"satul ", "sat ", "comuna ", "com ", "loc "} {
								vName = strings.TrimPrefix(vName, pref)
							}
							vName = strings.TrimSpace(vName)
							if pt, ok := villageCenterMap[cty+"|"+vName]; ok && isInsideCountyBounds(pt, c.Judet) {
								fallbackPt = pt
								foundVCenter = true
								break
							}
						}
					}
				}

				if foundVCenter {
					results = append(results, GeocodeResult{
						CUI:         int32(c.CUI),
						Lat:         int32(math.Round(fallbackPt.Lat * 1e6)),
						Lon:         int32(math.Round(fallbackPt.Lon * 1e6)),
						Status:      "VILLAGE_CENTER_FALLBACK",
						Description: fmt.Sprintf("Centrul așezării rurale %s (fără stradă mapată)", c.Loc),
					})
					resolvedCount++
					ruralCount++
				}
			} else {
				cJud := cleanText(c.Judet)
				foundUrbanFallback := false
				var fallbackPt Point
				var fallbackStatus, fallbackDesc string

				if cJud == "bucuresti" {
					sec := ""
					if c.Sector != nil && *c.Sector >= 1 && *c.Sector <= 6 {
						sec = fmt.Sprintf("%d", *c.Sector)
					} else {
						for s := 1; s <= 6; s++ {
							if strings.Contains(cleanText(c.Loc), fmt.Sprintf("sector %d", s)) ||
								strings.Contains(cleanText(c.Loc), fmt.Sprintf("sectorul %d", s)) {
								sec = fmt.Sprintf("%d", s)
								break
							}
						}
					}

					if sec != "" {
						if pt, ok := bucharestSectorCentroids[sec]; ok && isInsideCountyBounds(pt, c.Judet) {
							fallbackPt = pt
							foundUrbanFallback = true
							fallbackStatus = "BUCHAREST_SECTOR_CENTROID"
							fallbackDesc = fmt.Sprintf("Centroid administrativ Sector %s București", sec)
						}
					}
				}

				if !foundUrbanFallback && strings.TrimSpace(c.Strada) == "" {
					candCities := getCandidateCities(c.Loc)
					for _, nc := range candCities {
						if pt, ok := villageCenterMap[cJud+"|"+nc]; ok && isInsideCountyBounds(pt, c.Judet) {
							fallbackPt = pt
							foundUrbanFallback = true
							fallbackStatus = "URBAN_LOCALITY_CENTROID"
							fallbackDesc = fmt.Sprintf("Centroidul localității urbane %s (fără stradă specificată)", c.Loc)
							break
						}
					}
				}

				if foundUrbanFallback {
					results = append(results, GeocodeResult{
						CUI:         int32(c.CUI),
						Lat:         int32(math.Round(fallbackPt.Lat * 1e6)),
						Lon:         int32(math.Round(fallbackPt.Lon * 1e6)),
						Status:      fallbackStatus,
						Description: fallbackDesc,
					})
					resolvedCount++
					urbanCount++
				}
			}
		}
	}

	fmt.Printf("✅ Geocoding completed in %v\n", time.Since(tProc).Round(time.Millisecond))
	if len(companies) > 0 {
		fmt.Printf("   • Total companii rezolvate: %d din %d (%.2f%%)\n", resolvedCount, len(companies), float64(resolvedCount)/float64(len(companies))*100)
	} else {
		fmt.Println("   • Nicio companie țintă de rezolvat.")
	}
	fmt.Printf("   • Urban: %d | Rural: %d\n", urbanCount, ruralCount)

	if dryRun {
		fmt.Println("\n======================================================================")
		fmt.Println("🔍  DRY-RUN FINALIZAT: Nu s-au efectuat modificări în baza de date.")
		fmt.Println("======================================================================")
		return nil
	}

	if len(results) == 0 {
		fmt.Println("\nℹ️  Nicio companie de actualizat. Migrarea s-a încheiat.")
		return nil
	}

	// Clamp any potential boundary outlier
	var outlierClamped int
	for i, r := range results {
		c := companies[i]
		pt := Point{Lat: float64(r.Lat) / 1e6, Lon: float64(r.Lon) / 1e6}
		if !isInsideCountyBounds(pt, c.Judet) {
			outlierClamped++
			capPt := countyCentroids[cleanText(c.Judet)]
			r.Lat = int32(math.Round(capPt.Lat * 1e6))
			r.Lon = int32(math.Round(capPt.Lon * 1e6))
			r.Status = "COUNTY_CENTROID_BOUND_GUARD"
			r.Description = fmt.Sprintf("Poziționat la centroidul județului %s (barieră strictă de graniță)", c.Judet)
			results[i] = r
		}
	}
	if outlierClamped > 0 {
		fmt.Printf("   • Rezultate ajustate la graniță: %d\n", outlierClamped)
	}

	// Save staging file
	stagingPath := resolvePath("data/geocoding_results_staging.csv")
	fmt.Printf("💾 Saving results to %s...\n", stagingPath)
	fStaging, err := os.Create(stagingPath)
	if err != nil {
		return fmt.Errorf("create staging file: %w", err)
	}
	wStaging := bufio.NewWriterSize(fStaging, 256*1024)
	wStaging.WriteString("cui,latitude_micro,longitude_micro,latitude,longitude,status,description\n")
	for _, r := range results {
		fmt.Fprintf(wStaging, "%d,%d,%d,%.6f,%.6f,%s,\"%s\"\n",
			r.CUI, r.Lat, r.Lon, float64(r.Lat)/1e6, float64(r.Lon)/1e6, r.Status, strings.ReplaceAll(r.Description, "\"", "\"\""))
	}
	wStaging.Flush()
	fStaging.Close()
	fmt.Printf("✅ Saved staging file %s\n", stagingPath)

	// Database Migration with Safe Zero-Bloat Pipeline
	fmt.Println("\n======================================================================")
	fmt.Println("🛡️  SAFE DATABASE MIGRATION TO SUPABASE (ZERO BLOAT PIPELINE)")
	fmt.Println("======================================================================")

	var initialDbSize, initialTableSize string
	_ = pool.QueryRow(ctx, "SELECT pg_size_pretty(pg_database_size(current_database()));").Scan(&initialDbSize)
	_ = pool.QueryRow(ctx, "SELECT pg_size_pretty(pg_total_relation_size('public.companies'));").Scan(&initialTableSize)
	fmt.Printf("📊 Dimensiuni Inițiale: Total Bază: %s | Tabel Companii + Indecși: %s\n\n", initialDbSize, initialTableSize)

	dropIndexes := len(results) >= 10000
	if dropIndexes {
		fmt.Println("🧹 Pasul 1: Ștergem temporar cei 8 indecși secundari pentru a elibera ~133 MB și a preveni bloat-ul...")
		tDrop := time.Now()
		dropSQL := `
			DROP INDEX IF EXISTS public.idx_companies_denumire_trgm;
			DROP INDEX IF EXISTS public.idx_companies_address;
			DROP INDEX IF EXISTS public.idx_companies_lat_lon;
			DROP INDEX IF EXISTS public.idx_companies_cifra_afaceri;
			DROP INDEX IF EXISTS public.idx_companies_caen;
			DROP INDEX IF EXISTS public.idx_companies_judet;
			DROP INDEX IF EXISTS public.idx_companies_salariati;
			DROP INDEX IF EXISTS public.idx_companies_forma_juridica;
		`
		if _, err := pool.Exec(ctx, dropSQL); err != nil {
			return fmt.Errorf("drop indexes: %w", err)
		}
		fmt.Printf("✅ Indecși secundari șterși în %v\n", time.Since(tDrop).Round(time.Millisecond))
	} else {
		fmt.Printf("ℹ️  Lot redus de companii (%d < 10.000): aplicăm actualizările direct fără ștergerea indecșilor.\n", len(results))
	}

	if batchSize <= 0 {
		batchSize = 5000
	}
	fmt.Printf("\n🚀 Pasul 2: Aplicăm coordonatele în batch-uri de %d cu VACUUM periodic...\n", batchSize)
	tUp := time.Now()
	totalUpdated := 0

	for i := 0; i < len(results); i += batchSize {
		end := i + batchSize
		if end > len(results) {
			end = len(results)
		}
		chunk := results[i:end]

		var sb strings.Builder
		sb.WriteString("UPDATE public.companies AS c SET latitude = v.lat, longitude = v.lon FROM (VALUES ")
		for j, r := range chunk {
			if j > 0 {
				sb.WriteString(",")
			}
			fmt.Fprintf(&sb, "(%d,%d,%d)", r.CUI, r.Lat, r.Lon)
		}
		sb.WriteString(") AS v(cui, lat, lon) WHERE c.cui = v.cui;")

		if _, err := pool.Exec(ctx, sb.String()); err != nil {
			return fmt.Errorf("batch update error at [%d:%d]: %w", i, end, err)
		}
		totalUpdated += len(chunk)

		if totalUpdated%50000 == 0 || totalUpdated == len(results) {
			tVac := time.Now()
			_, _ = pool.Exec(ctx, "VACUUM public.companies;")
			fmt.Printf("   • Progres: %6d / %6d firme (%.1f%%) — VACUUM a eliberat spațiul în %v\n",
				totalUpdated, len(results), float64(totalUpdated)/float64(len(results))*100, time.Since(tVac).Round(time.Millisecond))
		}
	}
	fmt.Printf("✅ Toate cele %d companii au fost actualizate în %v!\n\n", totalUpdated, time.Since(tUp).Round(time.Millisecond))

	fmt.Println("🧹 Pasul 3: Compactăm paginile fizice (VACUUM ANALYZE)...")
	tVacComp := time.Now()
	_, _ = pool.Exec(ctx, "VACUUM ANALYZE public.companies;")
	fmt.Printf("✅ Compactare finalizată în %v\n\n", time.Since(tVacComp).Round(time.Millisecond))

	if dropIndexes {
		fmt.Println("🔨 Pasul 4: Recreăm cei 8 indecși secundari curați și compacți...")
		tIdx := time.Now()
		createIndexStatements := []struct {
			name string
			sql  string
		}{
			{"idx_companies_lat_lon", "CREATE INDEX idx_companies_lat_lon ON public.companies (latitude, longitude) WHERE (latitude <> 0);"},
			{"idx_companies_caen", "CREATE INDEX idx_companies_caen ON public.companies (caen_code);"},
			{"idx_companies_judet", "CREATE INDEX idx_companies_judet ON public.companies (judet);"},
			{"idx_companies_forma_juridica", "CREATE INDEX idx_companies_forma_juridica ON public.companies (forma_juridica);"},
			{"idx_companies_salariati", "CREATE INDEX idx_companies_salariati ON public.companies (numar_salariati);"},
			{"idx_companies_cifra_afaceri", "CREATE INDEX idx_companies_cifra_afaceri ON public.companies (cifra_afaceri);"},
			{"idx_companies_address", "CREATE INDEX idx_companies_address ON public.companies (localitate, strada, numar_strada);"},
			{"idx_companies_denumire_trgm", "CREATE INDEX idx_companies_denumire_trgm ON public.companies USING gin (denumire gin_trgm_ops);"},
		}

		for _, idxDef := range createIndexStatements {
			tOne := time.Now()
			fmt.Printf("   • Construim indexul %-30s ...", idxDef.name)
			if _, err := pool.Exec(ctx, idxDef.sql); err != nil {
				return fmt.Errorf("build index %s: %w", idxDef.name, err)
			}
			fmt.Printf(" gata în %v\n", time.Since(tOne).Round(time.Millisecond))
		}
		fmt.Printf("✅ Toți indecșii au fost recreați în %v\n\n", time.Since(tIdx).Round(time.Millisecond))
	}

	fmt.Println("🧹 Pasul 5: Actualizăm statisticile planificatorului SQL (VACUUM ANALYZE)...")
	_, _ = pool.Exec(ctx, "VACUUM ANALYZE public.companies;")

	var finalDbSize, finalTableSize string
	_ = pool.QueryRow(ctx, "SELECT pg_size_pretty(pg_database_size(current_database()));").Scan(&finalDbSize)
	_ = pool.QueryRow(ctx, "SELECT pg_size_pretty(pg_total_relation_size('public.companies'));").Scan(&finalTableSize)

	fmt.Println("======================================================================")
	fmt.Println("🎉 MIGRARE SUPABASE FINALIZATĂ CU SUCCES! RAPORT FINAL:")
	fmt.Println("======================================================================")
	fmt.Printf("• Dimensiune tabel companii + indecși: %s\n", finalTableSize)
	fmt.Printf("• Dimensiune Totală Bază de Date:     %s (Limită plan: 500 MB)\n", finalDbSize)
	fmt.Printf("• Timp total execuție geocodare:      %v\n", time.Since(tAll).Round(time.Second))
	fmt.Println("======================================================================")

	// Refresh snapshot cache automatically
	return RunSnapshot(ctx, pool, "data/snapshot_cache.bin.gz")
}

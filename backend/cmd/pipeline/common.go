package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

func resolvePath(path string) string {
	candidates := []string{
		path,
		filepath.Join("..", path),
		filepath.Join("../..", path),
		filepath.Join("../../..", path),
	}
	for _, cand := range candidates {
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return path
}

type Point struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

var removeDiacriticsTransformer = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

func stripDiacritics(s string) string {
	res, _, err := transform.String(removeDiacriticsTransformer, s)
	if err != nil {
		return s
	}
	return res
}

func cleanText(s string) string {
	s = strings.ToLower(stripDiacritics(strings.TrimSpace(s)))
	s = strings.ReplaceAll(s, "-", " ")
	s = strings.ReplaceAll(s, ".", " ")
	s = strings.ReplaceAll(s, "'", " ")
	s = strings.ReplaceAll(s, ",", " ")
	return strings.Join(strings.Fields(s), " ")
}

// County Boundaries & Point-in-Polygon Lookup
type CountyPolygon struct {
	Name     string    `json:"name"`
	ISO      string    `json:"iso"`
	MinLat   float64   `json:"min_lat"`
	MaxLat   float64   `json:"max_lat"`
	MinLon   float64   `json:"min_lon"`
	MaxLon   float64   `json:"max_lon"`
	Polygons [][]Point `json:"polygons"`
}

type CountyLookup struct {
	counties []CountyPolygon
}

func loadCountyLookup(path string) (*CountyLookup, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var counties []CountyPolygon
	if err := json.Unmarshal(data, &counties); err != nil {
		return nil, err
	}
	return &CountyLookup{counties: counties}, nil
}

func pointInPolygon(pt Point, poly []Point) bool {
	if len(poly) < 3 {
		return false
	}
	inside := false
	j := len(poly) - 1
	for i := 0; i < len(poly); i++ {
		xi, yi := poly[i].Lon, poly[i].Lat
		xj, yj := poly[j].Lon, poly[j].Lat
		intersect := ((yi > pt.Lat) != (yj > pt.Lat)) &&
			(pt.Lon < (xj-xi)*(pt.Lat-yi)/(yj-yi)+xi)
		if intersect {
			inside = !inside
		}
		j = i
	}
	return inside
}

func (cl *CountyLookup) FindCounty(pt Point) string {
	for _, c := range cl.counties {
		if pt.Lat < c.MinLat || pt.Lat > c.MaxLat || pt.Lon < c.MinLon || pt.Lon > c.MaxLon {
			continue
		}
		for _, poly := range c.Polygons {
			if pointInPolygon(pt, poly) {
				return cleanText(c.Name)
			}
		}
	}
	return ""
}

// Localities & Spatial Grid
type Locality struct {
	Name   string
	County string
	Zip    string
	Lat    float64
	Lon    float64
}

type LocalityGrid struct {
	cellSize float64
	cells    map[string][]Locality
}

func newLocalityGrid(localitati []Locality, cellSize float64) *LocalityGrid {
	g := &LocalityGrid{
		cellSize: cellSize,
		cells:    make(map[string][]Locality, len(localitati)),
	}
	for _, l := range localitati {
		key := g.cellKey(l.Lat, l.Lon)
		g.cells[key] = append(g.cells[key], l)
	}
	return g
}

func (g *LocalityGrid) cellKey(lat, lon float64) string {
	x := int(math.Floor(lon / g.cellSize))
	y := int(math.Floor(lat / g.cellSize))
	return fmt.Sprintf("%d:%d", x, y)
}

func (g *LocalityGrid) FindNearest(lat, lon float64) Locality {
	x := int(math.Floor(lon / g.cellSize))
	y := int(math.Floor(lat / g.cellSize))

	var best Locality
	minDist := math.MaxFloat64

	for r := 0; r <= 3; r++ {
		foundInRing := false
		for dx := -r; dx <= r; dx++ {
			for dy := -r; dy <= r; dy++ {
				if r > 0 && int(math.Abs(float64(dx))) < r && int(math.Abs(float64(dy))) < r {
					continue
				}
				k := fmt.Sprintf("%d:%d", x+dx, y+dy)
				for _, loc := range g.cells[k] {
					d := math.Hypot(loc.Lat-lat, loc.Lon-lon)
					if d < minDist {
						minDist = d
						best = loc
						foundInRing = true
					}
				}
			}
		}
		if foundInRing {
			return best
		}
	}
	return best
}

func (g *LocalityGrid) FindNearestInCounty(lat, lon float64, county string) Locality {
	cleanCounty := cleanText(county)
	x := int(math.Floor(lon / g.cellSize))
	y := int(math.Floor(lat / g.cellSize))

	var best Locality
	minDist := math.MaxFloat64

	for r := 0; r <= 4; r++ {
		foundInRing := false
		for dx := -r; dx <= r; dx++ {
			for dy := -r; dy <= r; dy++ {
				if r > 0 && int(math.Abs(float64(dx))) < r && int(math.Abs(float64(dy))) < r {
					continue
				}
				k := fmt.Sprintf("%d:%d", x+dx, y+dy)
				for _, loc := range g.cells[k] {
					if cleanText(loc.County) != cleanCounty {
						continue
					}
					d := math.Hypot(loc.Lat-lat, loc.Lon-lon)
					if d < minDist {
						minDist = d
						best = loc
						foundInRing = true
					}
				}
			}
		}
		if foundInRing {
			return best
		}
	}
	return g.FindNearest(lat, lon)
}

func (g *LocalityGrid) FindNearby(lat, lon, maxMeters float64) []Locality {
	x := int(math.Floor(lon / g.cellSize))
	y := int(math.Floor(lat / g.cellSize))

	var results []Locality
	p0 := Point{Lat: lat, Lon: lon}
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			k := fmt.Sprintf("%d:%d", x+dx, y+dy)
			for _, loc := range g.cells[k] {
				pLoc := Point{Lat: loc.Lat, Lon: loc.Lon}
				if distanceMeters(p0, pLoc) <= maxMeters {
					results = append(results, loc)
				}
			}
		}
	}
	return results
}

func loadLocalitati(path string) ([]Locality, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	r := csv.NewReader(f)
	_, _ = r.Read() // skip header

	var locs []Locality
	for {
		rec, err := r.Read()
		if err != nil {
			break
		}
		if len(rec) >= 9 {
			lat, _ := strconv.ParseFloat(rec[7], 64)
			lon, _ := strconv.ParseFloat(rec[8], 64)
			locs = append(locs, Locality{
				Name:   rec[1],
				County: rec[3],
				Zip:    strings.TrimSpace(rec[5]),
				Lat:    lat,
				Lon:    lon,
			})
		}
	}
	return locs, nil
}

func distanceMeters(p1, p2 Point) float64 {
	const earthRadius = 6371000.0
	dLat := (p2.Lat - p1.Lat) * math.Pi / 180.0
	dLon := (p2.Lon - p1.Lon) * math.Pi / 180.0
	lat1 := p1.Lat * math.Pi / 180.0
	lat2 := p2.Lat * math.Pi / 180.0

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Sin(dLon/2)*math.Sin(dLon/2)*math.Cos(lat1)*math.Cos(lat2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadius * c
}

func getCandidateCities(loc string) []string {
	clean := cleanText(loc)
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
		cPart := cleanText(part)
		add(cPart)
		if strings.Contains(part, "-") {
			for _, sp := range strings.Split(part, "-") {
				add(cleanText(sp))
			}
		}
	}
	add(clean)
	if strings.Contains(clean, "-") {
		for _, sp := range strings.Split(clean, "-") {
			add(cleanText(sp))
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
			add(cleanText(part))
		}
		add(cleanText(locA))
	}
	if strings.Contains(loc, "â") || strings.Contains(loc, "Â") {
		locI := strings.ReplaceAll(strings.ReplaceAll(loc, "â", "î"), "Â", "Î")
		partsI := strings.FieldsFunc(locI, func(r rune) bool {
			return r == ',' || r == ';'
		})
		for _, part := range partsI {
			add(cleanText(part))
		}
		add(cleanText(locI))
	}

	return candidates
}

var majorMunicipalities = map[string]Point{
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

func isUrbanLocality(loc string) bool {
	clean := cleanText(loc)
	if strings.Contains(clean, "bucuresti") || strings.HasPrefix(clean, "sector") {
		return true
	}
	if strings.Contains(clean, "municipiul") || strings.HasPrefix(clean, "mun ") || strings.HasPrefix(clean, "mun.") ||
		strings.Contains(clean, "orasul") || strings.HasPrefix(clean, "oras ") || strings.HasPrefix(clean, "oras.") {
		return true
	}
	for muni := range majorMunicipalities {
		if strings.Contains(clean, muni) {
			return true
		}
	}
	return false
}

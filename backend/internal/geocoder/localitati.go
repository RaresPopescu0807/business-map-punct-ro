package geocoder

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"unicode"
)

type Point struct {
	Lat float64
	Lon float64
}

type LocalitatiGeocoder struct {
	// key: normalized "judet:localitate" -> Point
	settlementMap map[string]Point
	// key: zip code -> Point
	zipMap map[string]Point
	// key: normalized "judet" -> Point (county centroid fallback)
	countyMap map[string]Point
}

// Bucharest sector coordinates (approximate centroids)
var bucharestSectors = map[int16]Point{
	1: {Lat: 44.4722, Lon: 26.0623},
	2: {Lat: 44.4501, Lon: 26.1352},
	3: {Lat: 44.4183, Lon: 26.1554},
	4: {Lat: 44.3854, Lon: 26.1152},
	5: {Lat: 44.4051, Lon: 26.0651},
	6: {Lat: 44.4302, Lon: 26.0253},
}

var defaultBucharestCenter = Point{Lat: 44.4323, Lon: 26.1063}

func NewLocalitatiGeocoder(csvPath string) (*LocalitatiGeocoder, error) {
	file, err := os.Open(csvPath)
	if err != nil {
		return nil, fmt.Errorf("open localitati csv: %w", err)
	}
	defer file.Close()

	reader := csv.NewReader(file)
	// Header: id, nume, diacritice, judet, auto, zip, populatie, lat, lng
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	_ = header

	g := &LocalitatiGeocoder{
		settlementMap: make(map[string]Point, 20000),
		zipMap:        make(map[string]Point, 20000),
		countyMap:     make(map[string]Point, 50),
	}

	for {
		rec, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		if len(rec) < 9 {
			continue
		}

		nume := rec[1]
		diacritice := rec[2]
		judet := rec[3]
		zip := strings.TrimSpace(rec[5])
		latStr := rec[7]
		lngStr := rec[8]

		lat, err1 := strconv.ParseFloat(latStr, 64)
		lng, err2 := strconv.ParseFloat(lngStr, 64)
		if err1 != nil || err2 != nil || lat == 0 || lng == 0 {
			continue
		}

		pt := Point{Lat: lat, Lon: lng}

		// Store by ZIP if valid
		if len(zip) >= 4 {
			g.zipMap[zip] = pt
		}

		// Store normalized (judet, nume) and (judet, diacritice)
		normJudet := NormalizeString(judet)
		normNume := NormalizeString(nume)
		normDiacritice := NormalizeString(diacritice)

		g.settlementMap[fmt.Sprintf("%s:%s", normJudet, normNume)] = pt
		if normDiacritice != normNume {
			g.settlementMap[fmt.Sprintf("%s:%s", normJudet, normDiacritice)] = pt
		}

		// County centroid (first town encountered in county as simple fallback)
		if _, exists := g.countyMap[normJudet]; !exists {
			g.countyMap[normJudet] = pt
		}
	}

	return g, nil
}

// Lookup finds coordinates for a given judet, localitate, sector, and postal code
func (g *LocalitatiGeocoder) Lookup(judet, localitate string, sector *int16, postalCode string, cui int64) (float64, float64, bool) {
	normJudet := NormalizeString(judet)

	// 1. Bucharest special handling
	if normJudet == "bucuresti" {
		var base Point
		if sector != nil && *sector >= 1 && *sector <= 6 {
			base = bucharestSectors[*sector]
		} else {
			// Extract sector from localitate string (e.g. "Bucureşti Sectorul 1")
			extractedSector := extractSector(localitate)
			if extractedSector >= 1 && extractedSector <= 6 {
				base = bucharestSectors[extractedSector]
			} else {
				base = defaultBucharestCenter
			}
		}
		lat, lon := applyJitter(base.Lat, base.Lon, cui, 1200) // 1.2km radius jitter for sector area
		return lat, lon, true
	}

	// 2. Postal code lookup if available and present
	cleanZip := strings.TrimSpace(postalCode)
	if len(cleanZip) >= 5 {
		if pt, ok := g.zipMap[cleanZip]; ok {
			lat, lon := applyJitter(pt.Lat, pt.Lon, cui, 400)
			return lat, lon, true
		}
	}

	// 3. Exact Judet + Localitate match
	cleanLoc := cleanLocalityName(localitate)
	normLoc := NormalizeString(cleanLoc)
	key := fmt.Sprintf("%s:%s", normJudet, normLoc)

	if pt, ok := g.settlementMap[key]; ok {
		lat, lon := applyJitter(pt.Lat, pt.Lon, cui, 500)
		return lat, lon, true
	}

	// 4. Try matching parts if localitate has "Sat ... Comuna ..."
	parts := strings.Fields(normLoc)
	for _, p := range parts {
		if len(p) <= 3 {
			continue
		}
		subKey := fmt.Sprintf("%s:%s", normJudet, p)
		if pt, ok := g.settlementMap[subKey]; ok {
			lat, lon := applyJitter(pt.Lat, pt.Lon, cui, 600)
			return lat, lon, true
		}
	}

	// 5. County fallback
	if pt, ok := g.countyMap[normJudet]; ok {
		lat, lon := applyJitter(pt.Lat, pt.Lon, cui, 2500)
		return lat, lon, true
	}

	return 0, 0, false
}

// cleanLocalityName removes prefixes like "Municipiul ", "Oras ", "Sat ", etc.
func cleanLocalityName(loc string) string {
	s := strings.TrimSpace(loc)
	prefixes := []string{
		"Municipiul ", "Municipiului ",
		"Oraş ", "Oras ", "Orasul ",
		"Comuna ", "Sat ", "Satul ",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(strings.ToLower(s), strings.ToLower(p)) {
			s = s[len(p):]
			break
		}
	}
	return strings.TrimSpace(s)
}

func extractSector(loc string) int16 {
	l := strings.ToLower(loc)
	for i := 1; i <= 6; i++ {
		if strings.Contains(l, fmt.Sprintf("sector %d", i)) ||
			strings.Contains(l, fmt.Sprintf("sectorul %d", i)) ||
			strings.Contains(l, fmt.Sprintf("sector.%d", i)) {
			return int16(i)
		}
	}
	return 0
}

// NormalizeString converts to lowercase and strips Romanian diacritics
func NormalizeString(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		switch r {
		case 'ă', 'â':
			b.WriteRune('a')
		case 'î':
			b.WriteRune('i')
		case 'ș', 'ş':
			b.WriteRune('s')
		case 'ț', 'ţ':
			b.WriteRune('t')
		default:
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// applyJitter applies a deterministic pseudo-random scatter within radiusMeters
// based on CUI so identical settlements disperse nicely across Deck.gl
func applyJitter(lat, lon float64, cui int64, radiusMeters float64) (float64, float64) {
	if cui == 0 {
		return lat, lon
	}
	// Pseudo-random angle 0..2*pi
	h := uint64(cui) * 11400714819323198485
	angle := float64(h%36000) / 36000.0 * 2.0 * math.Pi

	// Distance between 0 and radiusMeters
	dist := math.Sqrt(float64((h>>16)%10000)/10000.0) * radiusMeters

	// Earth meters to degrees conversion (approximate for Romania lat ~45)
	const metersPerDegreeLat = 111132.95
	metersPerDegreeLon := 111132.95 * math.Cos(lat*math.Pi/180.0)

	dLat := (dist * math.Sin(angle)) / metersPerDegreeLat
	dLon := (dist * math.Cos(angle)) / metersPerDegreeLon

	return lat + dLat, lon + dLon
}

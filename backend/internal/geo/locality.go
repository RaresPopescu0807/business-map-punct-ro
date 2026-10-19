package geo

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

// Locality represents a Romanian administrative settlement (village, town, or city).
type Locality struct {
	Name   string
	County string
	Zip    string
	Lat    float64
	Lon    float64
}

// LocalityGrid indexes settlements spatially into uniform geographic degree grid cells for fast proximity search.
type LocalityGrid struct {
	cellSize float64
	cells    map[string][]Locality
}

// NewLocalityGrid partitions a slice of localities into spatial buckets with the given cell size in degrees.
func NewLocalityGrid(localitati []Locality, cellSize float64) *LocalityGrid {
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

// FindNearest performs expanding concentric ring searches to find the closest locality to the coordinates.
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

// FindNearestInCounty finds the nearest settlement constrained to a specific county.
func (g *LocalityGrid) FindNearestInCounty(lat, lon float64, county string) Locality {
	cleanCounty := CleanText(county)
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
					if CleanText(loc.County) != cleanCounty {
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

// FindNearby retrieves all localities within maxMeters of the specified coordinates.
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
				if DistanceMeters(p0, pLoc) <= maxMeters {
					results = append(results, loc)
				}
			}
		}
	}
	return results
}

// LoadLocalitati loads Romanian settlements from CSV into Locality records.
func LoadLocalitati(path string) ([]Locality, error) {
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

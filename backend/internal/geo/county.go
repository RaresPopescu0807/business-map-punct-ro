package geo

import (
	"encoding/json"
	"os"
)

// CountyPolygon defines the bounding box and boundary polygons of an administrative county.
type CountyPolygon struct {
	Name     string    `json:"name"`
	ISO      string    `json:"iso"`
	MinLat   float64   `json:"min_lat"`
	MaxLat   float64   `json:"max_lat"`
	MinLon   float64   `json:"min_lon"`
	MaxLon   float64   `json:"max_lon"`
	Polygons [][]Point `json:"polygons"`
}

// CountyLookup enables spatial point-in-polygon queries against the 42 official Romanian counties.
type CountyLookup struct {
	counties []CountyPolygon
}

// NewCountyLookup wraps a slice of CountyPolygons.
func NewCountyLookup(counties []CountyPolygon) *CountyLookup {
	return &CountyLookup{counties: counties}
}

// LoadCountyLookup parses the county boundaries GeoJSON/JSON file.
func LoadCountyLookup(path string) (*CountyLookup, error) {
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

// Counties returns the underlying list of county polygons.
func (cl *CountyLookup) Counties() []CountyPolygon {
	return cl.counties
}

// FindCounty returns the normalized county name containing the point, or empty string if outside all counties.
func (cl *CountyLookup) FindCounty(pt Point) string {
	for _, c := range cl.counties {
		if pt.Lat < c.MinLat || pt.Lat > c.MaxLat || pt.Lon < c.MinLon || pt.Lon > c.MaxLon {
			continue
		}
		for _, poly := range c.Polygons {
			if PointInPolygon(pt, poly) {
				return CleanText(c.Name)
			}
		}
	}
	return ""
}

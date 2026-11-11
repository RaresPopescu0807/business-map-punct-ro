// Package geo holds the small amount of plane geometry the pipeline needs: points,
// distances, polygons with holes, a grid index for point-in-polygon lookups, and
// nearest points on polylines. Distances use an equirectangular approximation, which is
// accurate to well under a metre at street scale in Romania.
package geo

import "math"

// Point is a WGS84 coordinate in decimal degrees.
type Point struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

const (
	earthRadiusMeters = 6_371_000.0
	// metersPerDegree is the length of a degree of latitude, and of longitude at the equator.
	metersPerDegree = earthRadiusMeters * math.Pi / 180
)

func radians(degrees float64) float64 { return degrees * math.Pi / 180 }

// DistanceMeters returns the haversine distance between two points.
func DistanceMeters(from, to Point) float64 {
	deltaLat := radians(to.Lat - from.Lat)
	deltaLon := radians(to.Lon - from.Lon)
	haversine := math.Sin(deltaLat/2)*math.Sin(deltaLat/2) +
		math.Cos(radians(from.Lat))*math.Cos(radians(to.Lat))*math.Sin(deltaLon/2)*math.Sin(deltaLon/2)
	return 2 * earthRadiusMeters * math.Atan2(math.Sqrt(haversine), math.Sqrt(1-haversine))
}

// Lerp returns the point at fraction of the way from start to end.
func Lerp(start, end Point, fraction float64) Point {
	return Point{Lat: start.Lat + fraction*(end.Lat-start.Lat), Lon: start.Lon + fraction*(end.Lon-start.Lon)}
}

// Centroid returns the mean of the points, false when there are none.
func Centroid(points []Point) (Point, bool) {
	if len(points) == 0 {
		return Point{}, false
	}
	var coordinateSum Point
	for _, point := range points {
		coordinateSum.Lat += point.Lat
		coordinateSum.Lon += point.Lon
	}
	pointCount := float64(len(points))
	return Point{Lat: coordinateSum.Lat / pointCount, Lon: coordinateSum.Lon / pointCount}, true
}

// MaxSpreadMeters returns the largest distance from the centroid of points to any of
// them, a cheap measure of how far apart a set of candidate locations is.
func MaxSpreadMeters(points []Point) float64 {
	centroid, ok := Centroid(points)
	if !ok {
		return 0
	}
	spreadMeters := 0.0
	for _, point := range points {
		spreadMeters = max(spreadMeters, DistanceMeters(centroid, point))
	}
	return spreadMeters
}

// Offset returns the point eastMeters east and northMeters north of point.
func Offset(point Point, eastMeters, northMeters float64) Point {
	return Point{Lat: point.Lat + northMeters/metersPerDegree, Lon: point.Lon + eastMeters/(metersPerDegree*math.Cos(radians(point.Lat)))}
}

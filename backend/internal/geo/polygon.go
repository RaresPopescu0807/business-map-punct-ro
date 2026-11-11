package geo

import "math"

// Polygon is an area bounded by one or more rings. A point is inside when it lies inside
// an odd number of rings, so inner rings (holes, enclaves) need no special treatment.
type Polygon struct {
	rings [][]Point
	box   boundingBox
}

func NewPolygon(rings [][]Point) *Polygon {
	polygon := &Polygon{rings: rings, box: emptyBoundingBox}
	for _, ring := range rings {
		for _, point := range ring {
			polygon.box = polygon.box.extend(point)
		}
	}
	return polygon
}

func (polygon *Polygon) Contains(point Point) bool {
	if !polygon.box.contains(point) {
		return false
	}
	inside := false
	for _, ring := range polygon.rings {
		for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
			if crossingLon, ok := edgeCrossingLon(ring[i], ring[j], point.Lat); ok && point.Lon < crossingLon {
				inside = !inside
			}
		}
	}
	return inside
}

// DistanceMeters returns how far point lies outside the polygon: 0 inside, otherwise the
// distance to its nearest edge.
func (polygon *Polygon) DistanceMeters(point Point) float64 {
	if polygon.Contains(point) {
		return 0
	}
	_, meters, ok := NearestOnLines(point, polygon.rings)
	if !ok {
		return math.Inf(1)
	}
	return meters
}

// crossingLons returns the longitudes where the rings cross the parallel at lat.
func (polygon *Polygon) crossingLons(lat float64) []float64 {
	var crossingLongitudes []float64
	for _, ring := range polygon.rings {
		for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
			if crossingLon, ok := edgeCrossingLon(ring[i], ring[j], lat); ok {
				crossingLongitudes = append(crossingLongitudes, crossingLon)
			}
		}
	}
	return crossingLongitudes
}

// edgeCrossingLon returns the longitude where the edge from start to end crosses the parallel at lat.
// The rule is half-open, an edge crosses when exactly one end lies north of lat, so that a
// vertex on the parallel is counted once; Contains and crossingLons share it so that the
// RegionIndex built from crossingLons agrees with Contains on every point.
func edgeCrossingLon(start, end Point, lat float64) (float64, bool) {
	if (start.Lat > lat) == (end.Lat > lat) {
		return 0, false
	}
	return start.Lon + (lat-start.Lat)*(end.Lon-start.Lon)/(end.Lat-start.Lat), true
}

// boundingBox is a bounding box in degrees, edges included.
type boundingBox struct{ minLat, maxLat, minLon, maxLon float64 }

// emptyBoundingBox contains no point, and extending it by a point gives that point's box.
var emptyBoundingBox = boundingBox{minLat: math.Inf(1), maxLat: math.Inf(-1), minLon: math.Inf(1), maxLon: math.Inf(-1)}

func (box boundingBox) extend(point Point) boundingBox {
	return boundingBox{min(box.minLat, point.Lat), max(box.maxLat, point.Lat), min(box.minLon, point.Lon), max(box.maxLon, point.Lon)}
}

func (box boundingBox) union(otherBox boundingBox) boundingBox {
	return boundingBox{min(box.minLat, otherBox.minLat), max(box.maxLat, otherBox.maxLat), min(box.minLon, otherBox.minLon), max(box.maxLon, otherBox.maxLon)}
}

func (box boundingBox) contains(point Point) bool {
	return point.Lat >= box.minLat && point.Lat <= box.maxLat && point.Lon >= box.minLon && point.Lon <= box.maxLon
}

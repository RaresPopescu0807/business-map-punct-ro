package geo

import "math"

// NearestOnLines returns the point of the polylines closest to point and its distance in
// metres; ok is false when there are no segments.
func NearestOnLines(point Point, polylines [][]Point) (nearest Point, meters float64, ok bool) {
	// Work in a local metric plane centred on point.
	metersPerDegreeLon := metersPerDegree * math.Cos(radians(point.Lat))
	toLocalPlane := func(vertex Point) (east, north float64) {
		return (vertex.Lon - point.Lon) * metersPerDegreeLon, (vertex.Lat - point.Lat) * metersPerDegree
	}

	nearestMeters := math.Inf(1)
	for _, polyline := range polylines {
		for i := 1; i < len(polyline); i++ {
			startEast, startNorth := toLocalPlane(polyline[i-1])
			endEast, endNorth := toLocalPlane(polyline[i])
			deltaEast, deltaNorth := endEast-startEast, endNorth-startNorth
			fraction := 0.0
			if lengthSquared := deltaEast*deltaEast + deltaNorth*deltaNorth; lengthSquared > 0 {
				fraction = math.Max(0, math.Min(1, -(startEast*deltaEast+startNorth*deltaNorth)/lengthSquared))
			}
			closestEast, closestNorth := startEast+fraction*deltaEast, startNorth+fraction*deltaNorth
			if segmentMeters := math.Hypot(closestEast, closestNorth); segmentMeters < nearestMeters {
				nearestMeters, nearest, ok = segmentMeters, Lerp(polyline[i-1], polyline[i], fraction), true
			}
		}
	}
	return nearest, nearestMeters, ok
}

// LengthMeters returns the length of the polyline.
func LengthMeters(polyline []Point) float64 {
	meters := 0.0
	for i := 1; i < len(polyline); i++ {
		meters += DistanceMeters(polyline[i-1], polyline[i])
	}
	return meters
}

// PointAlong returns the point of the polyline at meters from its start, or its last point
// when the polyline is shorter.
func PointAlong(polyline []Point, meters float64) Point {
	for i := 1; i < len(polyline); i++ {
		segmentMeters := DistanceMeters(polyline[i-1], polyline[i])
		if meters <= segmentMeters && segmentMeters > 0 {
			return Lerp(polyline[i-1], polyline[i], meters/segmentMeters)
		}
		meters -= segmentMeters
	}
	return polyline[len(polyline)-1]
}

// AlongMeters returns how far from the start of the polyline its point nearest to point lies.
func AlongMeters(polyline []Point, point Point) float64 {
	nearestMeters, along, walked := math.Inf(1), 0.0, 0.0
	for i := 1; i < len(polyline); i++ {
		nearest, meters, _ := NearestOnLines(point, [][]Point{polyline[i-1 : i+1]})
		if meters < nearestMeters {
			nearestMeters, along = meters, walked+DistanceMeters(polyline[i-1], nearest)
		}
		walked += DistanceMeters(polyline[i-1], polyline[i])
	}
	return along
}

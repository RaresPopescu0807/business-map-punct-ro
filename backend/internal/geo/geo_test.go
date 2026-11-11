package geo

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func squareRing(lat, lon, size float64) []Point {
	return []Point{{lat, lon}, {lat + size, lon}, {lat + size, lon + size}, {lat, lon + size}, {lat, lon}}
}

// ilfov surrounds bucuresti, like the real counties: an outer ring with a hole.
var (
	bucuresti = NewPolygon([][]Point{squareRing(44.3, 26.0, 0.2)})
	ilfov     = NewPolygon([][]Point{squareRing(44.2, 25.9, 0.4), squareRing(44.3, 26.0, 0.2)})
	giurgiu   = NewPolygon([][]Point{{{43.8, 25.9}, {44.2, 25.9}, {44.2, 26.3}, {43.8, 25.9}}}) // triangle
)

func TestPolygonContainsWithHole(t *testing.T) {
	center := Point{44.4, 26.1}
	if !bucuresti.Contains(center) || ilfov.Contains(center) {
		t.Error("a point in the hole belongs to the enclave only")
	}
	if !ilfov.Contains(Point{44.25, 25.95}) {
		t.Error("a point between the rings belongs to the outer polygon")
	}
}

func TestRegionIndexMatchesBruteForce(t *testing.T) {
	polygons := []*Polygon{ilfov, bucuresti, giurgiu}
	index := NewRegionIndex(polygons, 0.03)
	random := rand.New(rand.NewPCG(1, 2))
	for range 20_000 {
		point := Point{Lat: 43.7 + random.Float64()*1.0, Lon: 25.8 + random.Float64()*0.7}
		want := -1
		for polygonID, polygon := range polygons {
			if polygon.Contains(point) {
				want = polygonID
			}
		}
		if got := index.Locate(point); got != want {
			t.Fatalf("Locate(%v) = %d, want %d", point, got, want)
		}
	}
	if got := index.Locate(Point{40, 20}); got != -1 {
		t.Errorf("point outside the grid: got %d", got)
	}
}

func TestNearestOnLines(t *testing.T) {
	streetLine := [][]Point{{{46.0, 23.0}, {46.0, 23.01}}}
	nearest, meters, ok := NearestOnLines(Point{46.001, 23.005}, streetLine)
	if !ok || math.Abs(nearest.Lat-46.0) > 1e-9 || math.Abs(nearest.Lon-23.005) > 1e-9 {
		t.Fatalf("nearest = %v, want {46 23.005}", nearest)
	}
	if math.Abs(meters-111.2) > 1 {
		t.Errorf("distance = %.1f m, want ~111 m", meters)
	}
	if _, _, ok := NearestOnLines(Point{}, nil); ok {
		t.Error("no segments should report !ok")
	}
}

func TestPolygonDistance(t *testing.T) {
	squarePolygon := NewPolygon([][]Point{{{46.0, 23.0}, {46.01, 23.0}, {46.01, 23.01}, {46.0, 23.01}, {46.0, 23.0}}})
	if distance := squarePolygon.DistanceMeters(Point{46.005, 23.005}); distance != 0 {
		t.Errorf("inside: %.1f m, want 0", distance)
	}
	if distance := squarePolygon.DistanceMeters(Point{46.011, 23.005}); math.Abs(distance-111.2) > 1 {
		t.Errorf("north of it: %.1f m, want ~111 m", distance)
	}
}

func TestCentroidAndSpread(t *testing.T) {
	centroid, ok := Centroid([]Point{{46, 23}, {46.002, 23}})
	if !ok || math.Abs(centroid.Lat-46.001) > 1e-9 {
		t.Fatalf("centroid = %v", centroid)
	}
	if spread := MaxSpreadMeters([]Point{{46, 23}, {46.002, 23}}); math.Abs(spread-111.2) > 1 {
		t.Errorf("spread = %.1f m, want ~111 m", spread)
	}
}

func TestRegionIndexOverlapping(t *testing.T) {
	// Village outlines may overlap each other; LocateAll must return every one.
	polygons := []*Polygon{
		NewPolygon([][]Point{squareRing(46.0, 23.0, 0.1)}),
		NewPolygon([][]Point{squareRing(46.05, 23.05, 0.1)}),
		NewPolygon([][]Point{squareRing(46.02, 23.02, 0.01)}), // inside the first
	}
	index := NewRegionIndex(polygons, 0.003)
	random := rand.New(rand.NewPCG(3, 4))
	for range 20_000 {
		point := Point{Lat: 45.95 + random.Float64()*0.25, Lon: 22.95 + random.Float64()*0.25}
		var want []int
		for polygonID, polygon := range polygons {
			if polygon.Contains(point) {
				want = append(want, polygonID)
			}
		}
		got := index.LocateAll(point)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("LocateAll(%v) = %v, want %v", point, got, want)
		}
	}
}

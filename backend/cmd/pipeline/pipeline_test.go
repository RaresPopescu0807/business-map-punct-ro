package main

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"testing"
)

func TestCountyBoundariesPointInPolygon(t *testing.T) {
	cl, err := loadCountyLookup(resolvePath("data/county_boundaries.json"))
	if err != nil {
		t.Fatalf("Failed to load county lookup: %v", err)
	}

	scenarios := []struct {
		name          string
		pt            Point
		expectedCounty string
	}{
		{
			name:          "Cluj-Napoca Central Square (Piata Unirii)",
			pt:            Point{Lat: 46.7694, Lon: 23.5898},
			expectedCounty: "cluj",
		},
		{
			name:          "Alba Iulia Citadel",
			pt:            Point{Lat: 46.0697, Lon: 23.5714},
			expectedCounty: "alba",
		},
		{
			name:          "Bucharest University Square",
			pt:            Point{Lat: 44.4355, Lon: 26.1025},
			expectedCounty: "bucuresti",
		},
		{
			name:          "Timisoara Victory Square",
			pt:            Point{Lat: 45.7537, Lon: 21.2257},
			expectedCounty: "timis",
		},
		{
			name:          "Iasi Palace of Culture",
			pt:            Point{Lat: 47.1572, Lon: 27.5872},
			expectedCounty: "iasi",
		},
		{
			name:          "Constanta Ovid Square (Piata Ovidiu)",
			pt:            Point{Lat: 44.1744, Lon: 28.6583},
			expectedCounty: "constanta",
		},
		{
			name:          "Outlier: Budapest, Hungary (Outside Romania)",
			pt:            Point{Lat: 47.4979, Lon: 19.0402},
			expectedCounty: "",
		},
		{
			name:          "Outlier: Black Sea deep water (Outside County)",
			pt:            Point{Lat: 43.5000, Lon: 30.5000},
			expectedCounty: "",
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			found := cl.FindCounty(sc.pt)
			if found != sc.expectedCounty {
				t.Errorf("Point %v: expected county '%s', got '%s'", sc.pt, sc.expectedCounty, found)
			}
		})
	}
}

func TestSnapshotCacheIntegrity(t *testing.T) {
	cachePath := resolvePath("data/snapshot_cache.bin.gz")
	f, err := os.Open(cachePath)
	if err != nil {
		t.Fatalf("Failed to open snapshot cache file: %v", err)
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("Failed to create gzip reader: %v", err)
	}
	defer gz.Close()

	var points [][]any
	dec := json.NewDecoder(gz)
	if err := dec.Decode(&points); err != nil {
		t.Fatalf("Failed to decode snapshot JSON: %v", err)
	}

	t.Logf("Snapshot contains %d company points", len(points))
	if len(points) < 800000 {
		t.Errorf("Expected at least 800,000 points, got %d", len(points))
	}

	// Verify sample points
	var outliersCount int
	for _, pt := range points {
		if len(pt) < 7 {
			t.Fatalf("Point row has invalid length: %v", pt)
		}
		lon, okLon := pt[1].(float64)
		lat, okLat := pt[2].(float64)
		if !okLon || !okLat {
			t.Fatalf("Point coordinates not float64: %v, %v", pt[1], pt[2])
		}
		if lat < 43.5 || lat > 48.5 || lon < 20.0 || lon > 30.0 {
			outliersCount++
		}
	}

	t.Logf("Verified %d points. Outliers outside Romania bounding box: %d", len(points), outliersCount)
	if outliersCount > 0 {
		t.Errorf("Found %d points outside Romania bounding box!", outliersCount)
	}
}

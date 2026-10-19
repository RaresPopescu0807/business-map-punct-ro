package snapshot

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
)

func TestSnapshotCacheIntegrity(t *testing.T) {
	cachePath := geo.ResolvePath("data/snapshot_cache.bin.gz")
	f, err := os.Open(cachePath)
	if err != nil {
		t.Skipf("Skipping snapshot cache integrity test: file %s not found", cachePath)
		return
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("Failed to open gzip reader: %v", err)
	}
	defer gz.Close()

	var points [][]any
	dec := json.NewDecoder(gz)
	if err := dec.Decode(&points); err != nil {
		t.Fatalf("Failed to decode JSON from snapshot: %v", err)
	}

	t.Logf("Snapshot contains %d company points", len(points))
	if len(points) == 0 {
		t.Fatal("Snapshot cache is empty!")
	}

	outliers := 0
	for _, p := range points {
		if len(p) < 3 {
			t.Fatalf("Invalid point record format: %+v", p)
		}
		lon, ok1 := p[1].(float64)
		lat, ok2 := p[2].(float64)
		if !ok1 || !ok2 {
			t.Fatalf("Invalid coordinate types: lon=%v, lat=%v", p[1], p[2])
		}

		// Broad Romania bounding box: lat [43.5, 48.5], lon [20.0, 30.0]
		if lat < 43.5 || lat > 48.5 || lon < 20.0 || lon > 30.0 {
			outliers++
		}
	}

	t.Logf("Verified %d points. Outliers outside Romania bounding box: %d", len(points), outliers)
	if outliers > 0 {
		t.Errorf("Found %d points outside Romania geographic bounding box in snapshot cache!", outliers)
	}
}

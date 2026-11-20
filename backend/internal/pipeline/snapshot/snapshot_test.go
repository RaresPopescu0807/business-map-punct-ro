package snapshot

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

func TestEncode(t *testing.T) {
	locations := []repository.MapLocation{
		{Lon: 21230000, Lat: 45750000, Companies: 2, Turnover: 400, Employees: 0, NetResult: -50, Debts: 1},
		{Lon: 21240000, Lat: 45760000, Companies: 1, Turnover: 500, Employees: 3, NetResult: 80},
		{Lon: 26100000, Lat: 44430000, Companies: 1, Turnover: 700, Employees: 12, NetResult: 20, Debts: 4},
	}
	gzippedSnapshot, err := encode(locations, 2024, []int16{2024, 2025})
	if err != nil {
		t.Fatal(err)
	}
	gzipReader, err := gzip.NewReader(bytes.NewReader(gzippedSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	var decodedSnapshot map[string]any
	if err := json.NewDecoder(gzipReader).Decode(&decodedSnapshot); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"companies": 4.0, "turnover": 1600.0, "employees": 15.0, "net_result": 50.0, "debts": 5000.0,
		"lon":  []any{21230000.0, 10000.0, 4860000.0},
		"lat":  []any{45750000.0, 10000.0, -1330000.0},
		"n":    []any{2.0, 1.0, 1.0},
		"year": 2024.0, "years": []any{2024.0, 2025.0},
	}
	if !reflect.DeepEqual(decodedSnapshot, want) {
		t.Errorf("decoded %v\nwant    %v", decodedSnapshot, want)
	}
}

func TestYearName(t *testing.T) {
	if got := yearName("snapshot.json.gz", 2024); got != "snapshot-2024.json.gz" {
		t.Errorf("yearName = %q", got)
	}
}

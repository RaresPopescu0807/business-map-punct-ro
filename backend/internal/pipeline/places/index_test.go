package places

import (
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/sources/osm"
)

func box(minLat, minLon, maxLat, maxLon float64) [][]geo.Point {
	return [][]geo.Point{{
		{Lat: minLat, Lon: minLon}, {Lat: maxLat, Lon: minLon}, {Lat: maxLat, Lon: maxLon},
		{Lat: minLat, Lon: maxLon}, {Lat: minLat, Lon: minLon},
	}}
}

func TestSettlementAt(t *testing.T) {
	builder := build(&osm.Extract{
		Boundaries: []osm.Boundary{{CountyName: "Cluj", Name: "Florești", UATKind: address.Comuna, Rings: box(46.0, 23.0, 46.1, 23.1)}},
		Places: []osm.Place{
			{Name: "Florești", PlaceTag: "village", Point: geo.Point{Lat: 46.05, Lon: 23.05}},
			{Name: "Luna de Sus", PlaceTag: "village", Point: geo.Point{Lat: 46.01, Lon: 23.01}},
		},
		Outlines: []osm.Outline{
			{Name: "Luna de Sus", Rings: box(46.00, 23.00, 46.04, 23.04)},
			{Name: "Tăuți", Rings: box(46.06, 23.06, 46.09, 23.09)},        // mapped only as an area
			{Name: "Florești", Rings: box(46.035, 23.035, 46.065, 23.065)}, // overlaps both
			// Tagged as Luna de Sus but holding the seat village's centre: the whole commune,
			// dropped.
			{Name: "Luna de Sus", Rings: box(46.0, 23.0, 46.1, 23.1)},
		},
	})
	uat := builder.uatAt(geo.Point{Lat: 46.05, Lon: 23.05})
	if uat == nil || uat.osmName != "Florești" || len(uat.settlements) != 3 {
		t.Fatalf("UAT = %+v", uat)
	}
	if luna := uat.settlementsByKey["luna de sus"]; len(luna.outlines) != 1 {
		t.Errorf("the outline holding another village's centre is dropped: Luna de Sus has %d outlines", len(luna.outlines))
	}
	if tauti := uat.settlementsByKey["tauti"]; tauti.Centre != (geo.Point{Lat: 46.075, Lon: 23.075}) {
		t.Errorf("a settlement known only by its outline is centred on it, got %v", tauti.Centre)
	}
	tests := []struct {
		name   string
		point  geo.Point
		tagged []string
		want   string
	}{
		{"inside an outline, nearer another village", geo.Point{Lat: 46.032, Lon: 23.032}, nil, "Luna de Sus"},
		{"the outline wins over a tag", geo.Point{Lat: 46.02, Lon: 23.02}, []string{"Florești"}, "Luna de Sus"},
		{"a settlement known only by its outline", geo.Point{Lat: 46.08, Lon: 23.08}, nil, "Tăuți"},
		{"overlapping outlines fall back to the tag", geo.Point{Lat: 46.037, Lon: 23.037}, []string{"Florești"}, "Florești"},
		{"outside all outlines: the tag", geo.Point{Lat: 46.09, Lon: 23.01}, []string{"Luna de Sus"}, "Luna de Sus"},
		{"outside all outlines, no tag: the nearest", geo.Point{Lat: 46.07, Lon: 23.01}, nil, "Florești"},
	}
	for _, tt := range tests {
		if got := builder.settlementAt(uat, tt.point, tt.tagged...); got == nil || got.OSMName != tt.want {
			t.Errorf("%s: got %v, want %s", tt.name, got, tt.want)
		}
	}
}

func TestWayAcrossBorder(t *testing.T) {
	builder := build(&osm.Extract{
		Boundaries: []osm.Boundary{
			{CountyName: "Sibiu", Name: "Sibiu", UATKind: address.Municipiu, Rings: box(45.7, 24.0, 45.8, 24.1)},
			{CountyName: "Sibiu", Name: "Cisnădie", UATKind: address.Oras, Rings: box(45.7, 24.1, 45.8, 24.2)},
		},
		Places: []osm.Place{
			{Name: "Sibiu", PlaceTag: "city", Point: geo.Point{Lat: 45.75, Lon: 24.05}},
			{Name: "Cisnădie", PlaceTag: "town", Point: geo.Point{Lat: 45.75, Lon: 24.15}},
		},
		Streets: []osm.StreetWay{
			// Two segments in Sibiu, then two in Cisnădie.
			{Name: "Strada Lungă", Points: []geo.Point{{Lat: 45.75, Lon: 24.09}, {Lat: 45.75, Lon: 24.095}, {Lat: 45.75, Lon: 24.105}, {Lat: 45.75, Lon: 24.11}}},
			// One segment, from Sibiu into Cisnădie: a street of Cisnădie only.
			{Name: "Strada Morii", Points: []geo.Point{{Lat: 45.74, Lon: 24.097}, {Lat: 45.74, Lon: 24.11}}},
		},
	})
	sibiu, cisnadie := builder.uatAt(geo.Point{Lat: 45.75, Lon: 24.05}), builder.uatAt(geo.Point{Lat: 45.75, Lon: 24.15})
	if got := sibiu.StreetsNamed("lunga"); len(got) != 1 || got[0].Anchor.Lon >= 24.1 {
		t.Errorf("Sibiu's stretch of a way across the border: %+v", got)
	}
	if got := cisnadie.StreetsNamed("lunga"); len(got) != 1 || got[0].Anchor.Lon < 24.095 {
		t.Errorf("Cisnădie's stretch of the way: %+v", got)
	}
	if got := sibiu.StreetsNamed("morii"); len(got) != 0 || len(cisnadie.StreetsNamed("morii")) != 1 {
		t.Errorf("a way with one point in Sibiu is no street of Sibiu: %+v", got)
	}
}

func TestPostcodePoints(t *testing.T) {
	index := Build(&osm.Extract{
		Boundaries: []osm.Boundary{{CountyName: "Cluj", Name: "Cluj-Napoca", UATKind: address.Municipiu, Rings: box(46.0, 23.0, 46.1, 23.1)}},
		Addresses: []osm.Address{
			{StreetName: "Strada Florilor", HouseNumber: "1", Postcode: "400123", Point: geo.Point{Lat: 46.05, Lon: 23.05}},
			{StreetName: "Strada Florilor", HouseNumber: "3", Postcode: "3400", Point: geo.Point{Lat: 46.06, Lon: 23.05}}, // an old code
		},
	})
	uat := index.uats[0]
	if got := uat.PostcodePoints("400123"); len(got) != 1 || got[0] != (geo.Point{Lat: 46.05, Lon: 23.05}) {
		t.Errorf("points of 400123 = %v", got)
	}
	if got := uat.PostcodePoints("3400"); len(got) != 0 {
		t.Errorf("an old code is not indexed: %v", got)
	}
}

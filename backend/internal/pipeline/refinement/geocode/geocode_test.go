package geocode

import (
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
)

func TestExtractEmbeddedNumber(t *testing.T) {
	tests := []struct {
		street      string
		houseNumber string
		wantStreet  string
		wantNumber  string
	}{
		{"Strada Florilor 12", "", "Strada Florilor", "12"},
		{"Strada Florilor nr. 5A", "", "Strada Florilor", "5A"},
		{"Strada Florilor", "10", "Strada Florilor", "10"},
		{"Calea Victoriei 100/A", "", "Calea Victoriei", "100/A"},
		{"Bulevardul Unirii", "", "Bulevardul Unirii", ""},
	}

	for _, tt := range tests {
		gotStreet, gotNumber := extractEmbeddedNumber(tt.street, tt.houseNumber)
		if gotStreet != tt.wantStreet || gotNumber != tt.wantNumber {
			t.Errorf("extractEmbeddedNumber(%q, %q) = (%q, %q), want (%q, %q)",
				tt.street, tt.houseNumber, gotStreet, gotNumber, tt.wantStreet, tt.wantNumber)
		}
	}
}

func TestNormalizeStreetVariants(t *testing.T) {
	variants := normalizeStreetVariants("Bulevardul Gen. Dr. Carol Davila")
	if len(variants) == 0 {
		t.Fatal("expected variants, got empty")
	}

	foundCarolDavila := false
	for _, variant := range variants {
		if variant == "carol davila" || variant == "general doctor carol davila" {
			foundCarolDavila = true
			break
		}
	}
	if !foundCarolDavila {
		t.Errorf("expected variants to contain 'carol davila' or 'general doctor carol davila', got %v", variants)
	}
}

func TestExtractBlockAndZone(t *testing.T) {
	block := extractBlock("Str. Rozelor", "nr. 4", "bl. A2, sc. B, ap. 10")
	if block != "a2" {
		t.Errorf("expected block 'a2', got %q", block)
	}

	zone, isZone := extractZone("Cartierul Marasti")
	if !isZone || zone != "marasti" {
		t.Errorf("expected zone 'marasti', got isZone=%v, zone=%q", isZone, zone)
	}
}

func TestTokenOverlap(t *testing.T) {
	tokens1 := []string{"rebreanu", "liviu"}
	tokens2 := []string{"liviu", "rebreanu", "bulevardul"}

	matched, ratio := computeTokenOverlap(tokens1, tokens2)
	if matched != 2 {
		t.Errorf("expected 2 matches, got %d", matched)
	}
	if ratio < 0.6 {
		t.Errorf("expected ratio >= 0.6, got %f", ratio)
	}
}

func TestParseNumber(t *testing.T) {
	tests := []struct {
		input       string
		wantNumber  string
		wantNumeric float64
	}{
		{"12", "12", 12},
		{"14A", "14a", 14},
		{"F.N.", "f n", 0},
	}

	for _, tt := range tests {
		gotNumber, gotNumeric := parseNumber(tt.input)
		if gotNumber != tt.wantNumber || gotNumeric != tt.wantNumeric {
			t.Errorf("parseNumber(%q) = (%q, %f), want (%q, %f)",
				tt.input, gotNumber, gotNumeric, tt.wantNumber, tt.wantNumeric)
		}
	}
}

func TestInterpolationHelpers(t *testing.T) {
	series := []numberedPoint{
		{num: 10, pt: geo.Point{Lat: 46.0, Lon: 23.0}},
		{num: 20, pt: geo.Point{Lat: 46.0, Lon: 24.0}},
		{num: 30, pt: geo.Point{Lat: 46.0, Lon: 25.0}},
	}

	t.Run("interpolate between numbers", func(t *testing.T) {
		pt, lower, upper, ok := InterpolateBetweenNumbers(series, 15, 40)
		if !ok {
			t.Fatal("expected interpolation to succeed")
		}
		if lower.num != 10 || upper.num != 20 {
			t.Errorf("expected lower=10, upper=20, got lower=%.0f, upper=%.0f", lower.num, upper.num)
		}
		if pt.Lon != 23.5 {
			t.Errorf("expected interpolated lon=23.5, got %f", pt.Lon)
		}
	})

	t.Run("interpolate exceeding max span fails", func(t *testing.T) {
		_, _, _, ok := InterpolateBetweenNumbers(series, 15, 5)
		if ok {
			t.Fatal("expected interpolation to fail due to maxSpan exceeded")
		}
	})

	t.Run("find nearest number point", func(t *testing.T) {
		pt, closestNum, diff, ok := FindNearestNumberPoint(series, 22, 4)
		if !ok {
			t.Fatal("expected nearest point search to succeed")
		}
		if closestNum != 20 || diff != 2 {
			t.Errorf("expected closestNum=20, diff=2, got closest=%.0f, diff=%.0f", closestNum, diff)
		}
		if pt.Lon != 24.0 {
			t.Errorf("expected lon=24.0, got %f", pt.Lon)
		}
	})

	t.Run("interpolate along street polyline", func(t *testing.T) {
		polyline := &StreetPolyline{
			Points:   []geo.Point{{Lat: 46.0, Lon: 23.0}, {Lat: 46.0, Lon: 25.0}},
			CumDists: []float64{0, 1000},
			Length:   1000,
			MinNum:   1,
			MaxNum:   100,
		}

		pt, ratio, maxNum, ok := InterpolateAlongStreet(polyline, 50, 100)
		if !ok {
			t.Fatal("expected polyline interpolation to succeed")
		}
		if maxNum != 100 {
			t.Errorf("expected maxNum=100, got %f", maxNum)
		}
		if ratio < 0.48 || ratio > 0.51 {
			t.Errorf("expected ratio ~0.495, got %f", ratio)
		}
		if pt.Lon < 23.9 || pt.Lon > 24.1 {
			t.Errorf("expected pt.Lon ~24.0, got %f", pt.Lon)
		}
	})
}

func TestHierarchicalMatcherPrecedence(t *testing.T) {
	mockIndex := &OSMSpatialIndex{
		ExactAddresses: map[string]geo.Point{
			"cluj|cluj napoca|memorandumului|10": {Lat: 46.7690, Lon: 23.5870},
		},
		StreetPolylines: map[string]*StreetPolyline{
			"cluj|cluj napoca|memorandumului": {
				Points:   []geo.Point{{Lat: 46.7680, Lon: 23.5850}, {Lat: 46.7700, Lon: 23.5900}},
				CumDists: []float64{0, 500},
				Length:   500,
				MinNum:   1,
				MaxNum:   30,
			},
		},
		CL: geo.NewCountyLookup([]geo.CountyPolygon{
			{
				Name:   "cluj",
				MinLat: 46.0, MaxLat: 47.5,
				MinLon: 23.0, MaxLon: 24.5,
				Polygons: [][]geo.Point{
					{{Lat: 46.0, Lon: 23.0}, {Lat: 47.5, Lon: 23.0}, {Lat: 47.5, Lon: 24.5}, {Lat: 46.0, Lon: 24.5}},
				},
			},
		}),
	}

	matcher := NewHierarchicalMatcher(map[string]float64{}, map[string]ResolvedStreetPoint{})

	// 1. Exact match should be selected
	ctxExact := NewMatchContext(CompanyRow{
		CUI:    123456,
		Judet:  "Cluj",
		Loc:    "Cluj-Napoca",
		Strada: "Memorandumului",
		Numar:  "10",
	}, "")

	detail, ok := matcher.Match(ctxExact, mockIndex)
	if !ok {
		t.Fatal("expected match, got none")
	}
	if detail.Status != "OSM_ROOFTOP_EXACT" {
		t.Errorf("expected status 'OSM_ROOFTOP_EXACT', got %s", detail.Status)
	}

	// 2. Proportional fallback when house number not in exactAddresses
	ctxProp := NewMatchContext(CompanyRow{
		CUI:    123457,
		Judet:  "Cluj",
		Loc:    "Cluj-Napoca",
		Strada: "Memorandumului",
		Numar:  "15",
	}, "")

	detailProp, ok := matcher.Match(ctxProp, mockIndex)
	if !ok {
		t.Fatal("expected proportional match, got none")
	}
	if detailProp.Status != "OSM_STREET_POLYLINE_PROPORTIONAL" {
		t.Errorf("expected status 'OSM_STREET_POLYLINE_PROPORTIONAL', got %s", detailProp.Status)
	}
}

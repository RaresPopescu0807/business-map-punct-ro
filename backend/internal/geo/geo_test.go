package geo

import "testing"

func TestCountyBoundariesPointInPolygon(t *testing.T) {
	cl, err := LoadCountyLookup(ResolvePath("data/county_boundaries.json"))
	if err != nil {
		t.Fatalf("Failed to load county lookup: %v", err)
	}

	scenarios := []struct {
		name           string
		pt             Point
		expectedCounty string
	}{
		{
			name:           "Cluj-Napoca Central Square (Piata Unirii)",
			pt:             Point{Lat: 46.7694, Lon: 23.5898},
			expectedCounty: "cluj",
		},
		{
			name:           "Alba Iulia Citadel",
			pt:             Point{Lat: 46.0689, Lon: 23.5719},
			expectedCounty: "alba",
		},
		{
			name:           "Bucharest University Square",
			pt:             Point{Lat: 44.4355, Lon: 26.1025},
			expectedCounty: "bucuresti",
		},
		{
			name:           "Timisoara Victory Square",
			pt:             Point{Lat: 45.7537, Lon: 21.2257},
			expectedCounty: "timis",
		},
		{
			name:           "Iasi Palace of Culture",
			pt:             Point{Lat: 47.1573, Lon: 27.5869},
			expectedCounty: "iasi",
		},
		{
			name:           "Constanta Ovid Square (Piata Ovidiu)",
			pt:             Point{Lat: 44.1742, Lon: 28.6583},
			expectedCounty: "constanta",
		},
		{
			name:           "Outlier: Budapest, Hungary (Outside Romania)",
			pt:             Point{Lat: 47.4979, Lon: 19.0402},
			expectedCounty: "",
		},
		{
			name:           "Outlier: Black Sea deep water (Outside County)",
			pt:             Point{Lat: 43.5000, Lon: 30.5000},
			expectedCounty: "",
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			found := cl.FindCounty(sc.pt)
			if found != sc.expectedCounty {
				t.Errorf("FindCounty(%+v) = %q; expected %q", sc.pt, found, sc.expectedCounty)
			}
		})
	}
}

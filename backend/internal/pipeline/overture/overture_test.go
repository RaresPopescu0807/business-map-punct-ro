package overture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNameKey(t *testing.T) {
	for _, names := range [][2]string{
		{"MARMUR FIT S.R.L.", "MarmurFit"},
		{"ZUB DENT SRL-D", "ZUB-Dent"},
		{"S.C. IRON REMAT S.A.", "Iron Remat"},
		{"ŞIC MODA INDUSTRY S.R.L.", "Sic Moda Industry"},
	} {
		if nameKey(names[0]) == "" || nameKey(names[0]) != nameKey(names[1]) {
			t.Errorf("nameKey(%q) = %q, nameKey(%q) = %q", names[0], nameKey(names[0]), names[1], nameKey(names[1]))
		}
	}
	if key := nameKey("AB S.R.L."); key != "" {
		t.Errorf("a short name gives %q", key)
	}
}

func TestPlaceKeys(t *testing.T) {
	keys := placeKeys("Iron Remat - Fier vechi")
	if len(keys) != 3 || !strings.Contains(strings.Join(keys, "|"), nameKey("IRON REMAT SRL")) {
		t.Errorf("placeKeys = %q", keys)
	}
}

func TestStreetOf(t *testing.T) {
	for line, want := range map[string]string{
		"Strada Vasile Alecsandri 2":                       "Strada Vasile Alecsandri",
		"Str. Constantin Brâncoveanu Nr. 421":              "Str. Constantin Brâncoveanu",
		"Bloc C1, Nr 19, Etaj 2, Strada Luminii 19, Ap. 9": "Strada Luminii",
		"3a, Strada Pintea Viteazul 3a":                    "Strada Pintea Viteazul",
		"Strada Tudor Vladimirescu":                        "Strada Tudor Vladimirescu",
		"Corp C14, Strada Interioară 1/A, Etaj 1":          "Strada Interioară",
	} {
		if street := streetOf(line); street != want {
			t.Errorf("streetOf(%q) = %q, want %q", line, street, want)
		}
	}
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "places.csv")
	if err := os.WriteFile(path, []byte(`name,address,lat,lon
Alfa Dent,"Corp C14, Strada Interioară 1, Etaj 1",44.445,26.161
Kappa Market,Șoseaua Pantelimon 1,44.445,26.161
Kappa Market,Șoseaua Pantelimon 2,44.445,26.161
Kappa Market,Șoseaua Pantelimon 3,44.445,26.161
Kappa Market,Șoseaua Pantelimon 4,44.445,26.161
`), 0o644); err != nil {
		t.Fatal(err)
	}
	places, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if named := places.Named("ALFA DENT S.R.L."); len(named) != 1 || named[0].Street.NameKey != "interioara" {
		t.Errorf("Alfa Dent: %+v", named)
	}
	if named := places.Named("KAPPA MARKET SRL"); named != nil {
		t.Errorf("a chain's places: %d", len(named))
	}
	if places, err := Load(filepath.Join(t.TempDir(), "missing.csv")); places != nil || err != nil {
		t.Errorf("missing file: %v, %v", places, err)
	}
}

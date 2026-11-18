package tax_payers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixtureTaxpayer returns testdata/answer.json's company as generic JSON, for tests to change.
func fixtureTaxpayer(t *testing.T) map[string]any {
	t.Helper()
	fixtureJSON, err := os.ReadFile("testdata/answer.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Found []map[string]any }
	if err := json.Unmarshal(fixtureJSON, &fixture); err != nil {
		t.Fatal(err)
	}
	return fixture.Found[0]
}

// setField sets a field of a generic taxpayer by its path, "date_generale.cod_CAEN".
func setField(taxpayer map[string]any, path string, value any) {
	section, field, _ := strings.Cut(path, ".")
	taxpayer[section].(map[string]any)[field] = value
}

// sampleDir returns data/raw_data/anaf_sample (git-ignored), or skips the test.
func sampleDir(t *testing.T) string {
	t.Helper()
	directory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		candidate := filepath.Join(directory, "data", "raw_data", "anaf_sample")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		if parent := filepath.Dir(directory); parent != directory {
			directory = parent
		} else {
			t.Skip("no data/raw_data/anaf_sample")
		}
	}
}

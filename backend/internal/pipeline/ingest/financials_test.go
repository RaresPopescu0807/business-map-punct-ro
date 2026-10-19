package ingest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseFinancialFile(t *testing.T) {
	tempDir := t.TempDir()
	filePath := filepath.Join(tempDir, "financials_2025_test.csv")

	content := `cui,caen,active_imob,active_circ,stocuri,creante,casa,chelt_avans,datorii,venit_avans,provizioane,capitaluri,cap_varsat,patrimoniu,cifra_afaceri,venit_tot,chelt_tot,profit_brut,pierdere_bruta,profit_net,pierdere_neta,numar_salariati
123456,111,1000,2000,300,400,500,0,600,0,0,700,800,0,50000,60000,45000,15000,0,12000,0,5
789012,6201,2000,3000,0,100,50,0,200,0,0,1000,1000,0,100000,120000,90000,30000,0,25000,0,10
invalid_cui,6201,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0
`
	if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	records, err := ParseFinancialFile(filePath)
	if err != nil {
		t.Fatalf("unexpected error parsing financial file: %v", err)
	}

	if len(records) != 2 {
		t.Fatalf("expected 2 records, got %d", len(records))
	}

	rec1, ok := records[123456]
	if !ok {
		t.Fatalf("expected record for CUI 123456")
	}
	if rec1.CaenCode != "0111" {
		t.Errorf("expected CaenCode 0111, got %s", rec1.CaenCode)
	}
	if rec1.CifraAfaceri != 50000 {
		t.Errorf("expected CifraAfaceri 50000, got %d", rec1.CifraAfaceri)
	}
	if rec1.NumarSalariati != 5 {
		t.Errorf("expected NumarSalariati 5, got %d", rec1.NumarSalariati)
	}

	rec2, ok := records[789012]
	if !ok {
		t.Fatalf("expected record for CUI 789012")
	}
	if rec2.CaenCode != "6201" {
		t.Errorf("expected CaenCode 6201, got %s", rec2.CaenCode)
	}
	if rec2.NumarSalariati != 10 {
		t.Errorf("expected NumarSalariati 10, got %d", rec2.NumarSalariati)
	}
}

func TestLoadFinancials(t *testing.T) {
	tempDir := t.TempDir()

	file1 := filepath.Join(tempDir, "balance_2025_part1.csv")
	content1 := `header
111111,6201,0,0,0,0,0,0,0,0,0,0,0,0,100,100,80,20,0,18,0,1
`
	if err := os.WriteFile(file1, []byte(content1), 0644); err != nil {
		t.Fatalf("failed to write test file 1: %v", err)
	}

	file2 := filepath.Join(tempDir, "balance_2025_part2.csv")
	content2 := `header
222222,6202,0,0,0,0,0,0,0,0,0,0,0,0,200,200,150,50,0,45,0,2
`
	if err := os.WriteFile(file2, []byte(content2), 0644); err != nil {
		t.Fatalf("failed to write test file 2: %v", err)
	}

	fileIgnore := filepath.Join(tempDir, "balance_2024.csv")
	contentIgnore := `header
333333,6203,0,0,0,0,0,0,0,0,0,0,0,0,300,300,200,100,0,90,0,3
`
	if err := os.WriteFile(fileIgnore, []byte(contentIgnore), 0644); err != nil {
		t.Fatalf("failed to write ignored test file: %v", err)
	}

	financials, err := LoadFinancials(tempDir)
	if err != nil {
		t.Fatalf("unexpected error loading financials: %v", err)
	}

	if len(financials) != 2 {
		t.Fatalf("expected 2 aggregated records, got %d", len(financials))
	}
	if _, ok := financials[111111]; !ok {
		t.Errorf("missing record for CUI 111111")
	}
	if _, ok := financials[222222]; !ok {
		t.Errorf("missing record for CUI 222222")
	}
	if _, ok := financials[333333]; ok {
		t.Errorf("unexpected record for CUI 333333 from 2024 file")
	}
}

func TestFormatCaenCode(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"111", "0111"},
		{"6201", "6201"},
		{"1", "0001"},
		{"", ""},
		{"abc", "abc"},
	}

	for _, tt := range tests {
		actual := formatCaenCode(tt.input)
		if actual != tt.expected {
			t.Errorf("formatCaenCode(%q) = %q, expected %q", tt.input, actual, tt.expected)
		}
	}
}

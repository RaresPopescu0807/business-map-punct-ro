package tax_payers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// recordOf returns the fixture's record with changes (see setField).
func recordOf(t *testing.T, changes map[string]any) record {
	t.Helper()
	taxpayer := fixtureTaxpayer(t)
	for path, value := range changes {
		setField(taxpayer, path, value)
	}
	decoded := decodeTaxpayer(t, taxpayer)
	return newRecord(&decoded)
}

func TestApply(t *testing.T) {
	registerCompany := repository.Company{CUI: 14399840, CAEN: "4743", PostalCode: "3400", Block: "E47"}
	const domicileLine = "MUNICIPIUL BUCUREŞTI, SECTOR 2, STR. GARA HERĂSTRĂU, NR.6, CLADIREA GLOBALWORTH SQUARE, ET.1,2,3,5,8"
	vatPayer := repository.ANAFFound | repository.ANAFVAT | repository.ANAFForeignCapital // the fixture's ownership
	tests := []struct {
		name          string
		record        *record // nil: none
		company       repository.Company
		wantFlags     int16
		wantCheckedOn string
		wantCAEN      string
		wantPostcode  string
		wantDomicile  string
		wantAddresses int // 0 none, 1 the seat, 2 the seat and the domicile
	}{
		{"no record: as without ANAF", nil, registerCompany, 0, "", "4743", "3400", "", 0},
		{"not found: only the day asked", &record{checkedOn: "2026-11-12"}, registerCompany, 0, "2026-11-12", "4743", "3400", "", 0},
		{"found, the domicile in another sector", ptr(recordOf(t, nil)), registerCompany, vatPayer, "2026-11-12", "4754", "3400", domicileLine, 2},
		{"a six-digit postal code of ANAF's fills an old one",
			ptr(recordOf(t, map[string]any{"adresa_sediu_social.scod_Postal": "060787"})), registerCompany,
			vatPayer, "2026-11-12", "4754", "060787", domicileLine, 2},
		{"the register's six-digit postal code stays",
			ptr(recordOf(t, map[string]any{"adresa_sediu_social.scod_Postal": "060787"})),
			repository.Company{CUI: 14399840, CAEN: "4743", PostalCode: "021001"},
			vatPayer, "2026-11-12", "4754", "021001", domicileLine, 2},
		{"a code ANAF dropped the zero of", ptr(recordOf(t, map[string]any{"date_generale.cod_CAEN": "111"})), registerCompany,
			vatPayer, "2026-11-12", "0111", "3400", domicileLine, 2},
		{"no code: the statement's stays", ptr(recordOf(t, map[string]any{"date_generale.cod_CAEN": nil})), registerCompany,
			vatPayer, "2026-11-12", "4743", "3400", domicileLine, 2},
		{"the domicile is the seat",
			ptr(recordOf(t, map[string]any{"adresa_domiciliu_fiscal.ddenumire_Localitate": "Sector 6 Mun. Bucureşti",
				"adresa_domiciliu_fiscal.ddenumire_Strada": "Sos. Virtutii", "adresa_domiciliu_fiscal.dnumar_Strada": "148"})),
			registerCompany, vatPayer, "2026-11-12", "4754", "3400", "", 1},
		{"no domicile", ptr(recordOf(t, map[string]any{"adresa_domiciliu_fiscal.ddenumire_Localitate": ""})), registerCompany,
			vatPayer, "2026-11-12", "4754", "3400", "", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			records := map[int32]record{}
			if tt.record != nil {
				records[tt.company.CUI] = *tt.record
			}
			companies := []repository.Company{tt.company}
			companyAddresses := apply(companies, records)
			got := companies[0]
			if got.ANAFFlags != tt.wantFlags || got.ANAFCheckedOn != tt.wantCheckedOn || got.CAEN != tt.wantCAEN ||
				got.PostalCode != tt.wantPostcode || got.FiscalDomicile != tt.wantDomicile {
				t.Errorf("company %+v", got)
			}
			addressCount := 0
			if seat := companyAddresses[0].Seat; seat != nil {
				addressCount++
				if seat.Locality.Sector != 6 || seat.BlockKey != "e47" && tt.company.Block != "" {
					t.Errorf("seat %+v", *seat)
				}
			}
			if domicile := companyAddresses[0].FiscalDomicile; domicile != nil {
				addressCount++
				if domicile.Locality.Sector != 2 || domicile.Street.NameKey != "gara herastrau" {
					t.Errorf("fiscal domicile %+v", *domicile)
				}
			}
			if addressCount != tt.wantAddresses {
				t.Errorf("%d addresses, want %d", addressCount, tt.wantAddresses)
			}
		})
	}
}

func ptr[T any](value T) *T { return &value }

// TestDomicilesOfTheSample checks that one address spelled two ways is not stored as a
// fiscal domicile; it is skipped without data/raw_data/anaf_sample.
func TestDomicilesOfTheSample(t *testing.T) {
	directory := sampleDir(t)
	records := map[int32]record{}
	batchPaths, _ := filepath.Glob(filepath.Join(directory, "batch_*.json"))
	for _, batchPath := range batchPaths {
		var batch struct {
			Found    []taxpayerJSON
			NotFound []number
		}
		readJSON(t, batchPath, &batch)
		addRecords(records, batch.Found)
	}
	var largest []taxpayerJSON
	readJSON(t, filepath.Join(directory, "top1000_found.json"), &largest)
	addRecords(records, largest)

	var companies []repository.Company
	for cui := range records {
		companies = append(companies, repository.Company{CUI: cui})
	}
	apply(companies, records)
	domiciles := 0
	for _, company := range companies {
		if company.FiscalDomicile != "" {
			domiciles++
		}
	}
	// About 1% really differ.
	if share := 100 * float64(domiciles) / float64(len(companies)); share < 0.5 || share > 3 {
		t.Errorf("a fiscal domicile stored for %.2f%% of the companies, want 0.5%% to 3%%", share)
	}
}

func addRecords(records map[int32]record, found []taxpayerJSON) {
	for i := range found {
		records[int32(found[i].General.CUI)] = newRecord(&found[i])
	}
}

func readJSON(t *testing.T, path string, value any) {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(contents, value); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

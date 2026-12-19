package tax_payers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// recordOf returns the record of the fixture's row with changes.
func recordOf(changes ...func(*taxpayerRow)) record {
	return newRecord(ptr(fixtureRow(changes...)))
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
		{"found, the domicile in another sector", ptr(recordOf()), registerCompany, vatPayer, "2026-11-12", "4754", "3400", domicileLine, 2},
		{"a six-digit postal code of ANAF's fills an old one",
			ptr(recordOf(func(row *taxpayerRow) { row.SeatPostcode = "060787" })), registerCompany,
			vatPayer, "2026-11-12", "4754", "060787", domicileLine, 2},
		{"the register's six-digit postal code stays",
			ptr(recordOf(func(row *taxpayerRow) { row.SeatPostcode = "060787" })),
			repository.Company{CUI: 14399840, CAEN: "4743", PostalCode: "021001"},
			vatPayer, "2026-11-12", "4754", "021001", domicileLine, 2},
		{"a code ANAF dropped the zero of", ptr(recordOf(func(row *taxpayerRow) { row.CAEN = "111" })), registerCompany,
			vatPayer, "2026-11-12", "0111", "3400", domicileLine, 2},
		{"no code: the statement's stays", ptr(recordOf(func(row *taxpayerRow) { row.CAEN = "" })), registerCompany,
			vatPayer, "2026-11-12", "4743", "3400", domicileLine, 2},
		{"the domicile is the seat",
			ptr(recordOf(func(row *taxpayerRow) {
				row.DomicileLocality, row.DomicileStreet, row.DomicileNumber = "Sector 6 Mun. Bucureşti", "Sos. Virtutii", "148"
			})),
			registerCompany, vatPayer, "2026-11-12", "4754", "3400", "", 1},
		{"no domicile", ptr(recordOf(func(row *taxpayerRow) { row.DomicileLocality = "" })), registerCompany,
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

// TestApplyDates gives a company ANAF's dates, for its state in past years.
func TestApplyDates(t *testing.T) {
	cuiRecord := recordOf(func(row *taxpayerRow) {
		row.InactiveFrom, row.VATOnCollectionFrom, row.EFacturaFrom = "2023-05-10", "2022-01-01", "2022-07-01"
	})
	companies := []repository.Company{{CUI: 14399840}}
	apply(companies, map[int32]record{14399840: cuiRecord})
	if got := companies[0]; got.Inactive.From != "2023-05-10" || got.VATOnCollection.From != "2022-01-01" || got.EFacturaSince != "2022-07-01" {
		t.Errorf("company %+v", got)
	}
}

func ptr[T any](value T) *T { return &value }

// TestDomicilesOfTheSample checks that one address spelled two ways is not stored as a
// fiscal domicile; it needs data/raw_data/anaf_sample and ANAF_TEST_DATABASE_URL.
func TestDomicilesOfTheSample(t *testing.T) {
	directory := sampleDir(t)
	shard := testShard(t)
	answerPaths, _ := filepath.Glob(filepath.Join(directory, "batch_*.json"))
	for _, answerPath := range answerPaths {
		saveSampleAnswer(t, shard, readFile(t, answerPath))
	}
	// The largest companies, as a list of found taxpayers.
	var largest []json.RawMessage
	if err := json.Unmarshal(readFile(t, filepath.Join(directory, "top1000_found.json")), &largest); err != nil {
		t.Fatal(err)
	}
	for start := 0; start < len(largest); start += 100 {
		found, _ := json.Marshal(largest[start:min(start+100, len(largest))])
		saveSampleAnswer(t, shard, []byte(`{"found":`+string(found)+`,"notFound":[]}`))
	}

	records := map[int32]record{}
	if err := readRecords(t.Context(), shard, records); err != nil {
		t.Fatal(err)
	}
	var companies []repository.Company
	for cui, cuiRecord := range records {
		if cuiRecord.found() {
			companies = append(companies, repository.Company{CUI: cui})
		}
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
		t.Errorf("a fiscal domicile stored for %.2f%% of the %d companies, want 0.5%% to 3%%", share, len(companies))
	}
}

// saveSampleAnswer keeps an answer about the CUIs it names.
func saveSampleAnswer(t *testing.T, shard *sqlx.Tx, answer []byte) {
	t.Helper()
	var about struct {
		Found []struct {
			General struct{ CUI int64 } `json:"date_generale"`
		}
		NotFound []int64
	}
	if err := json.Unmarshal(answer, &about); err != nil {
		t.Fatal(err)
	}
	cuis := about.NotFound
	for _, found := range about.Found {
		cuis = append(cuis, found.General.CUI)
	}
	saveAnswer(t, shard, cuis, answer)
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return contents
}

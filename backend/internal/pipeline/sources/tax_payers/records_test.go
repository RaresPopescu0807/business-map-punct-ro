package tax_payers

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

func decodeTaxpayer(t *testing.T, taxpayer map[string]any) taxpayerJSON {
	t.Helper()
	taxpayerBytes, err := json.Marshal(taxpayer)
	if err != nil {
		t.Fatal(err)
	}
	var decoded taxpayerJSON
	if err := json.Unmarshal(taxpayerBytes, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestClassify(t *testing.T) {
	// The fixture's ownership is Romanian and foreign private capital.
	const found, vat = repository.ANAFFound | repository.ANAFForeignCapital, repository.ANAFVAT
	tests := []struct {
		name              string
		registrationState any
		change            map[string]any
		wantFlags         int16
		wantState         string
	}{
		{"registered", "INREGISTRAT din data 29.08.2006", nil, found | vat, "INREGISTRAT"},
		{"moved in", "TRANSFER(SOSIRE) din data 01.02.2019", nil, found | vat, "TRANSFER(SOSIRE)"},
		{"resumed", "RELUARE ACTIVITATE din data 03.04.2021", nil, found | vat, "RELUARE ACTIVITATE"},
		{"suspended", "SUSPENDARE ACTIVITATE din data 05.06.2023", nil, found | vat | repository.ANAFSuspended, "SUSPENDARE ACTIVITATE"},
		{"struck off", "RADIERE din data 07.08.2024", nil, found | vat | repository.ANAFStruckOff, "RADIERE"},
		{"merged", "DIZOLVARE FARA LICHIDARE(FUZIUNE) din data 09.10.2025", nil, found | vat | repository.ANAFWindingUp, "DIZOLVARE FARA LICHIDARE(FUZIUNE)"},
		{"an unknown state sets no bit", "INSOLVENTA din data 01.01.2026", nil, found | vat, "INSOLVENTA"},
		{"no state", "", nil, found | vat, ""},
		{"null state", nil, nil, found | vat, ""},
		{"inactive, e-Factura, VAT on collection, not VAT",
			"INREGISTRAT din data 29.08.2006",
			map[string]any{"stare_inactiv.statusInactivi": true, "date_generale.statusRO_e_Factura": true,
				"inregistrare_RTVAI.statusTvaIncasare": true, "inregistrare_scop_Tva.scpTVA": false},
			found | repository.ANAFInactive | repository.ANAFEFactura | repository.ANAFVATOnCollection, "INREGISTRAT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			taxpayer := fixtureTaxpayer(t)
			setField(taxpayer, "date_generale.stare_inregistrare", tt.registrationState)
			for path, value := range tt.change {
				setField(taxpayer, path, value)
			}
			decoded := decodeTaxpayer(t, taxpayer)
			flags, state := classify(&decoded)
			if flags != tt.wantFlags || state != tt.wantState {
				t.Errorf("classify = %d, %q; want %d, %q", flags, state, tt.wantFlags, tt.wantState)
			}
		})
	}
}

func TestNewRecordOfTheFixture(t *testing.T) {
	decoded := decodeTaxpayer(t, fixtureTaxpayer(t))
	cuiRecord := newRecord(&decoded)
	want := record{
		checkedOn: "2026-11-12", flags: repository.ANAFFound | repository.ANAFVAT | repository.ANAFForeignCapital, state: "INREGISTRAT", caen: "4754",
		seat:         anafAddress{county: "MUNICIPIUL BUCUREŞTI", locality: "Sector 6 Mun. Bucureşti", street: "Şos. Virtuţii", number: "148", postcode: "60787"},
		domicile:     anafAddress{county: "MUNICIPIUL BUCUREŞTI", locality: "Sector 2 Mun. Bucureşti", street: "Str. Gara Herăstrău", number: "6"},
		domicileLine: "MUNICIPIUL BUCUREŞTI, SECTOR 2, STR. GARA HERĂSTRĂU, NR.6, CLADIREA GLOBALWORTH SQUARE, ET.1,2,3,5,8",
		vatPeriods:   []repository.DateRange{{From: "2002-02-01"}},
	}
	if !reflect.DeepEqual(cuiRecord, want) {
		t.Errorf("record %+v\nwant   %+v", cuiRecord, want)
	}
}

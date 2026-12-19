package tax_payers

import (
	"reflect"
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

func TestClassify(t *testing.T) {
	// The fixture's ownership is Romanian and foreign private capital.
	const found, vat = repository.ANAFFound | repository.ANAFForeignCapital, repository.ANAFVAT
	tests := []struct {
		name              string
		registrationState string
		change            func(*taxpayerRow)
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
		{"inactive, e-Factura, VAT on collection, not VAT", "INREGISTRAT din data 29.08.2006",
			func(row *taxpayerRow) {
				row.Inactive, row.EFactura, row.VATOnCollection, row.VAT = true, true, true, false
			},
			found | repository.ANAFInactive | repository.ANAFEFactura | repository.ANAFVATOnCollection, "INREGISTRAT"},
		{"state capital", "INREGISTRAT din data 29.08.2006",
			func(row *taxpayerRow) { row.Ownership = "PROPR.MIXTA-DE STAT SI PRIVAT AUTOHTON" },
			repository.ANAFFound | vat | repository.ANAFStateCapital, "INREGISTRAT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			row := fixtureRow(func(row *taxpayerRow) { row.RegistrationState = tt.registrationState })
			if tt.change != nil {
				tt.change(&row)
			}
			flags, state := classify(&row)
			if flags != tt.wantFlags || state != tt.wantState {
				t.Errorf("classify = %d, %q; want %d, %q", flags, state, tt.wantFlags, tt.wantState)
			}
		})
	}
}

// fixtureRecord is the record of testdata/answer.json's company, its VAT periods included.
var fixtureRecord = record{
	checkedOn: "2026-11-12", flags: repository.ANAFFound | repository.ANAFVAT | repository.ANAFForeignCapital, state: "INREGISTRAT", caen: "4754",
	seat:         anafAddress{county: "MUNICIPIUL BUCUREŞTI", locality: "Sector 6 Mun. Bucureşti", street: "Şos. Virtuţii", number: "148", postcode: "60787"},
	domicile:     anafAddress{county: "MUNICIPIUL BUCUREŞTI", locality: "Sector 2 Mun. Bucureşti", street: "Str. Gara Herăstrău", number: "6"},
	domicileLine: "MUNICIPIUL BUCUREŞTI, SECTOR 2, STR. GARA HERĂSTRĂU, NR.6, CLADIREA GLOBALWORTH SQUARE, ET.1,2,3,5,8",
	vatPeriods:   []repository.DateRange{{From: "2002-02-01"}},
}

func TestNewRecord(t *testing.T) {
	want := fixtureRecord
	want.vatPeriods = nil // added by readRecords
	if cuiRecord := newRecord(ptr(fixtureRow())); !reflect.DeepEqual(cuiRecord, want) {
		t.Errorf("record %+v\nwant   %+v", cuiRecord, want)
	}

	notFound := newRecord(&taxpayerRow{CUI: 999999991, CheckedOn: "2026-11-13"})
	if notFound.found() || !reflect.DeepEqual(notFound, record{checkedOn: "2026-11-13"}) {
		t.Errorf("not found: %+v", notFound)
	}
}

// TestRecordDates keeps ANAF's latest inactivity, VAT on collection and e-Factura dates; an end
// before the start ended an earlier period.
func TestRecordDates(t *testing.T) {
	cuiRecord := newRecord(ptr(fixtureRow(func(row *taxpayerRow) {
		row.InactiveFrom, row.InactiveTo = "2023-05-10", "2024-02-01"
		row.VATOnCollectionFrom, row.VATOnCollectionTo = "2022-01-01", "2019-12-31"
		row.EFacturaFrom = "2022-07-01"
	})))
	if want := (repository.DateRange{From: "2023-05-10", To: "2024-02-01"}); cuiRecord.inactive != want {
		t.Errorf("inactive %+v, want %+v", cuiRecord.inactive, want)
	}
	if want := (repository.DateRange{From: "2022-01-01"}); cuiRecord.vatOnCollection != want {
		t.Errorf("VAT on collection %+v, want %+v", cuiRecord.vatOnCollection, want)
	}
	if cuiRecord.eFacturaSince != "2022-07-01" {
		t.Errorf("e-Factura since %q", cuiRecord.eFacturaSince)
	}
}

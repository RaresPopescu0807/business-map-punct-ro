package repository

import "testing"

func TestVATRegisteredOn(t *testing.T) {
	company := Company{VATPeriods: []DateRange{{From: "2015-03-01", To: "2019-06-30"}, {From: "2022-01-01"}}}
	for date, want := range map[string]bool{
		"2014-12-31": false,
		"2015-12-31": true,
		"2019-12-31": false, // the first registration ended in June
		"2021-12-31": false,
		"2023-12-31": true, // the second still lasts
	} {
		if got := company.VATRegisteredOn(date); got != want {
			t.Errorf("VATRegisteredOn(%s) = %v, want %v", date, got, want)
		}
	}
}

func TestFlagsOn(t *testing.T) {
	company := Company{
		ANAFFlags:       ANAFFound | ANAFInactive,
		VATPeriods:      []DateRange{{From: "2022-01-01"}},
		Inactive:        DateRange{From: "2023-05-10", To: "2024-02-01"},
		VATOnCollection: DateRange{From: "2021-03-01"},
		EFacturaSince:   "2022-07-01",
	}
	for date, want := range map[string]int16{
		"2021-12-31": ANAFFound | ANAFVATOnCollection,
		"2022-12-31": ANAFFound | ANAFVAT | ANAFEFactura | ANAFVATOnCollection,
		"2023-12-31": ANAFFound | ANAFVAT | ANAFInactive | ANAFEFactura | ANAFVATOnCollection,
		"2024-12-31": ANAFFound | ANAFVAT | ANAFEFactura | ANAFVATOnCollection, // reactivated
	} {
		if got := company.FlagsOn(date); got != want {
			t.Errorf("FlagsOn(%s) = %b, want %b", date, got, want)
		}
	}
	if flags := (&Company{VATPeriods: company.VATPeriods}).FlagsOn("2023-12-31"); flags != 0 {
		t.Errorf("a company ANAF does not know: %b", flags)
	}
}

func TestNumberPlaces(t *testing.T) {
	village := Place{County: "Cluj", UAT: "Florești", UATKind: 3, Settlement: "Luna de Sus", Lat: 46_720_000, Lon: 23_420_000}
	commune := Place{County: "Cluj", UAT: "Florești", UATKind: 3}
	rows := []CompanyYear{
		{CUI: 1, Year: 2024, Place: village},
		{CUI: 2, Year: 2024, Place: commune},
		{CUI: 3, Year: 2024, Place: village},
		{CUI: 1, Year: 2023, Place: village},
		{CUI: 4, Year: 2023, Place: Place{County: "Cluj"}},
	}
	places := numberPlaces(rows)
	if len(places) != 3 {
		t.Fatalf("%d places, want 3: %+v", len(places), places)
	}
	for i, wantID := range []int32{1, 2, 1, 1, 3} {
		if rows[i].PlaceID != wantID {
			t.Errorf("row %d: place %d, want %d", i, rows[i].PlaceID, wantID)
		}
	}
	if got := places[0]; got.ID != 1 || got.Settlement != "Luna de Sus" || got.Lat != 46_720_000 {
		t.Errorf("first place %+v", got)
	}
}

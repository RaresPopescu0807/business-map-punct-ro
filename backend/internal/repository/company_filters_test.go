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

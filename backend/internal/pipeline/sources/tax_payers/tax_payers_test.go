package tax_payers

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

func TestRequestedCUIs(t *testing.T) {
	companies := []repository.Company{{CUI: 30}, {CUI: 10}, {CUI: 20}}
	if cuis := requestedCUIs(companies, 0); !slices.Equal(cuis, []int64{10, 20, 30}) {
		t.Errorf("all: %v", cuis)
	}
	if cuis := requestedCUIs(companies, 2); !slices.Equal(cuis, []int64{10, 20}) {
		t.Errorf("limit 2: %v", cuis)
	}
}

func TestRowRecord(t *testing.T) {
	// 23:30 UTC is already the next day in Bucharest.
	askedAt := time.Date(2026, 11, 12, 23, 30, 0, 0, time.UTC)

	notFound, err := rowRecord(nil, askedAt)
	if err != nil || notFound.found() || notFound.checkedOn != "2026-11-13" {
		t.Errorf("not found: %+v, %v", notFound, err)
	}

	taxpayer := fixtureTaxpayer(t)
	setField(taxpayer, "date_generale.data", "")
	taxpayerJSON, _ := json.Marshal(taxpayer)
	found, err := rowRecord(taxpayerJSON, askedAt)
	if err != nil || found.flags != repository.ANAFFound|repository.ANAFVAT|repository.ANAFForeignCapital || found.checkedOn != "2026-11-13" {
		t.Errorf("found without a date: %+v, %v", found, err)
	}
}

package tax_payers

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	minInterval = 20 * time.Millisecond
	retryWaits = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond, time.Millisecond}
	os.Exit(m.Run())
}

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

// answerBody finds the fixture's company under each CUI of found, changed by change.
func answerBody(t *testing.T, found, notFound []int32, change func(taxpayer map[string]any)) []byte {
	t.Helper()
	foundTaxpayers := []map[string]any{}
	for _, cui := range found {
		taxpayer := fixtureTaxpayer(t)
		setField(taxpayer, "date_generale.cui", cui)
		if change != nil {
			change(taxpayer)
		}
		foundTaxpayers = append(foundTaxpayers, taxpayer)
	}
	body, err := json.Marshal(map[string]any{"found": foundTaxpayers, "notFound": append([]int32{}, notFound...)})
	if err != nil {
		t.Fatal(err)
	}
	return body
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

// fakeFetcher finds every CUI but those of notFound, as the fixture's company, on 12 November.
type fakeFetcher struct {
	t        *testing.T
	notFound map[int32]bool
	requests [][]int32
	// onRequest runs before each answer, with the number of the request, from 1.
	onRequest func(requestNumber int)
}

func (fetcher *fakeFetcher) ask(ctx context.Context, cuis []int32) (answer, error) {
	if err := ctx.Err(); err != nil {
		return answer{}, err
	}
	fetcher.requests = append(fetcher.requests, slices.Clone(cuis))
	if fetcher.onRequest != nil {
		fetcher.onRequest(len(fetcher.requests))
	}
	var found, notFound []int32
	for _, cui := range cuis {
		if fetcher.notFound[cui] {
			notFound = append(notFound, cui)
		} else {
			found = append(found, cui)
		}
	}
	askedAt := time.Date(2026, 11, 12, 10, 15, 2, 0, bucharest)
	body := answerBody(fetcher.t, found, notFound, func(taxpayer map[string]any) {
		setField(taxpayer, "date_generale.data", bucharestDate(askedAt))
	})
	return answer{askedAt: askedAt, body: body}, nil
}

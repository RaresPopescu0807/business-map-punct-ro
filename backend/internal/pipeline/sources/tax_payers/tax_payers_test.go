package tax_payers

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// testCompanies returns count companies, CUIs 1 to count, listed backwards.
func testCompanies(count int) []repository.Company {
	companies := make([]repository.Company, count)
	for i := range companies {
		companies[i] = repository.Company{CUI: int32(count - i)}
	}
	return companies
}

// testStep fetches from a fakeFetcher into a temporary cache.
type testStep struct {
	options Options
	fetcher *fakeFetcher
}

func newTestStep(t *testing.T) *testStep {
	return &testStep{options: Options{CacheDir: filepath.Join(t.TempDir(), "anaf")}, fetcher: &fakeFetcher{t: t}}
}

func (step *testStep) fetch(ctx context.Context, companies []repository.Company) error {
	return fetch(ctx, companies, step.options, step.fetcher)
}

func (step *testStep) cacheFiles(t *testing.T) int {
	fileNames, err := filepath.Glob(filepath.Join(step.options.CacheDir, "*.json.gz"))
	if err != nil {
		t.Fatal(err)
	}
	return len(fileNames)
}

func TestFetchAsksInBatchesInCUIOrder(t *testing.T) {
	step := newTestStep(t)
	step.fetcher.notFound = map[int32]bool{7: true}
	if err := step.fetch(context.Background(), testCompanies(250)); err != nil {
		t.Fatal(err)
	}
	if len(step.fetcher.requests) != 3 {
		t.Fatalf("%d requests, want 3", len(step.fetcher.requests))
	}
	for i, wantSize := range []int{100, 100, 50} {
		request := step.fetcher.requests[i]
		if len(request) != wantSize || !slices.IsSorted(request) || request[0] != int32(i*100+1) {
			t.Errorf("request %d: %d CUIs from %d, sorted %v", i+1, len(request), request[0], slices.IsSorted(request))
		}
	}
	if files := step.cacheFiles(t); files != 3 {
		t.Errorf("%d cache files, want 3", files)
	}

	companies := testCompanies(250)
	if _, err := Read(companies, step.options.CacheDir); err != nil {
		t.Fatal(err)
	}
	for _, company := range companies {
		wantFlags := repository.ANAFFound | repository.ANAFVAT
		if company.CUI == 7 {
			wantFlags = 0
		}
		if company.ANAFFlags != wantFlags || company.ANAFCheckedOn != "2026-11-12" {
			t.Fatalf("company %d: flags %d, asked on %q", company.CUI, company.ANAFFlags, company.ANAFCheckedOn)
		}
	}

	step.fetcher.requests = nil
	if err := step.fetch(context.Background(), testCompanies(250)); err != nil || len(step.fetcher.requests) != 0 {
		t.Errorf("second fetch: %d requests, %v", len(step.fetcher.requests), err)
	}
}

func TestFetchLimit(t *testing.T) {
	step := newTestStep(t)
	step.options.Limit = 150
	if err := step.fetch(context.Background(), testCompanies(400)); err != nil {
		t.Fatal(err)
	}
	if len(step.fetcher.requests) != 2 || len(step.fetcher.requests[1]) != 50 || step.fetcher.requests[1][49] != 150 {
		t.Fatalf("%d requests, want 100 and 50 companies, up to CUI 150", len(step.fetcher.requests))
	}
	// Run again with the same limit, it asks nothing; with a higher one, about the next.
	if err := step.fetch(context.Background(), testCompanies(400)); err != nil || len(step.fetcher.requests) != 2 {
		t.Errorf("the same limit again: %d requests in all, %v", len(step.fetcher.requests), err)
	}
	step.options.Limit = 250
	if err := step.fetch(context.Background(), testCompanies(400)); err != nil {
		t.Fatal(err)
	}
	if last := step.fetcher.requests[len(step.fetcher.requests)-1]; len(step.fetcher.requests) != 3 || last[0] != 151 || len(last) != 100 {
		t.Errorf("a higher limit: %d requests, the last from %d", len(step.fetcher.requests), last[0])
	}
}

func TestFetchStopsWhenCancelled(t *testing.T) {
	step := newTestStep(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	step.fetcher.onRequest = func(requestNumber int) {
		if requestNumber == 2 {
			cancel() // Ctrl-C during the second request
		}
	}
	// The answer to the second request is kept; no third is made.
	err := step.fetch(ctx, testCompanies(500))
	if err == nil || !strings.Contains(err.Error(), "interrupted after 2 of 5 requests") {
		t.Fatalf("err = %v", err)
	}
	if len(step.fetcher.requests) != 2 || step.cacheFiles(t) != 2 {
		t.Errorf("%d requests, %d cache files; want 2 and 2", len(step.fetcher.requests), step.cacheFiles(t))
	}

	step.fetcher.requests, step.fetcher.onRequest = nil, nil
	if err := step.fetch(context.Background(), testCompanies(500)); err != nil {
		t.Fatal(err)
	}
	if len(step.fetcher.requests) != 3 || step.fetcher.requests[0][0] != 201 {
		t.Errorf("resumed with %d requests from %d", len(step.fetcher.requests), step.fetcher.requests[0][0])
	}
}

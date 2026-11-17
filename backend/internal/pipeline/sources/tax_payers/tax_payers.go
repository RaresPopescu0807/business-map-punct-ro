// Package tax_payers asks ANAF's taxpayer service about every company, caches the answers,
// and sets on each company its VAT and fiscal status, current CAEN code, postal code and
// fiscal domicile. It also returns ANAF's addresses of each company for the geocoder.
package tax_payers

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

type Options struct {
	CacheDir string
	Limit    int // Fetch looks only at the first Limit companies by CUI; 0 for all
}

// Addresses are ANAF's addresses of a company. FiscalDomicile is nil when it is the seat.
type Addresses struct {
	Seat           *address.Address
	FiscalDomicile *address.Address
}

// Read sets each company's ANAF fields from the cache, and returns ANAF's addresses of each
// company, in the order of companies.
func Read(companies []repository.Company, cacheDir string) ([]Addresses, error) {
	records, err := loadCache(cacheDir)
	if err != nil {
		return nil, err
	}
	missing := 0
	for _, company := range companies {
		if _, ok := records[company.CUI]; !ok {
			missing++
		}
	}
	if missing > 0 {
		fmt.Printf("    %d companies without an answer get no status: `pipeline anaf` (make pipeline-anaf) asks ANAF about them, about %v\n",
			missing, fetchTime(missing))
	}
	return apply(companies, records), nil
}

// Fetch asks ANAF about the companies the cache has no answer about. It caches each answer
// as it arrives, so an interrupted fetch resumes where it stopped.
func Fetch(ctx context.Context, companies []repository.Company, options Options) error {
	return fetch(ctx, companies, options, newClient())
}

const resumeHint = "the answers so far are cached, run it again to resume"

func fetch(ctx context.Context, companies []repository.Company, options Options, service fetcher) error {
	records, err := loadCache(options.CacheDir)
	if err != nil {
		return err
	}
	cuis := missingCUIs(companies, records, options.Limit)
	requests := (len(cuis) + maxBatch - 1) / maxBatch
	if requests == 0 {
		fmt.Println("    nothing to ask ANAF: every company has an answer")
		return nil
	}
	fmt.Printf("    asking ANAF about %d companies: %d requests, about %v\n", len(cuis), requests, fetchTime(len(cuis)))

	interrupted := func(done int) error {
		return fmt.Errorf("interrupted after %d of %d requests; %s", done, requests, resumeHint)
	}
	answerCache := cache{directory: options.CacheDir}
	fetchStarted := time.Now()
	for request := range requests {
		if ctx.Err() != nil {
			return interrupted(request)
		}
		batch := cuis[request*maxBatch : min((request+1)*maxBatch, len(cuis))]
		cuiAnswer, err := service.ask(ctx, batch)
		if errors.Is(err, context.Canceled) {
			return interrupted(request)
		}
		if err != nil {
			return fmt.Errorf("request %d of %d, CUIs %d to %d: %w; %s", request+1, requests, batch[0], batch[len(batch)-1], err, resumeHint)
		}
		if err := answerCache.write(cuiAnswer.askedAt, batch, cuiAnswer.body); err != nil {
			return fmt.Errorf("cache the answer about CUIs %d to %d: %w", batch[0], batch[len(batch)-1], err)
		}
		if done := request + 1; done%100 == 0 && done < requests {
			fmt.Printf("    %d of %d requests, about %v left\n", done, requests, fetchTime(len(cuis)-done*maxBatch))
		}
	}
	fmt.Printf("    asked ANAF %d times in %v\n", requests, time.Since(fetchStarted).Round(time.Second))
	return nil
}

func loadCache(cacheDir string) (map[int32]record, error) {
	loadStarted := time.Now()
	records, err := cache{directory: cacheDir}.load()
	if err != nil {
		return nil, fmt.Errorf("read the cache: %w", err)
	}
	fmt.Printf("    %d answers about companies in %s, read in %v\n", len(records), cacheDir, time.Since(loadStarted).Round(time.Millisecond))
	return records, nil
}

// missingCUIs returns, in CUI order, the companies without an answer.
func missingCUIs(companies []repository.Company, records map[int32]record, limit int) []int32 {
	companyCUIs := make([]int32, len(companies))
	for i, company := range companies {
		companyCUIs[i] = company.CUI
	}
	slices.Sort(companyCUIs)
	if limit > 0 && len(companyCUIs) > limit {
		fmt.Printf("    -anaf-limit %d: only the first %d companies by CUI, of %d\n", limit, limit, len(companyCUIs))
		companyCUIs = companyCUIs[:limit]
	}
	var cuis []int32
	for _, cui := range companyCUIs {
		if _, ok := records[cui]; !ok {
			cuis = append(cuis, cui)
		}
	}
	return cuis
}

func fetchTime(companyCount int) time.Duration {
	requests := (companyCount + maxBatch - 1) / maxBatch
	return (time.Duration(requests) * minInterval).Round(time.Second)
}

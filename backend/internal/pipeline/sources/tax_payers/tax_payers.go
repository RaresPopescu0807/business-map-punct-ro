// Package tax_payers reads ANAF's taxpayer answers from the consumer project's database and
// sets on each company its VAT and fiscal status, current CAEN code, postal code and fiscal
// domicile. It also returns ANAF's addresses of each company for the geocoder. The consumer
// project asks ANAF itself (consumer/ask-anaf.ts); Request only queues the companies.
package tax_payers

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

type Options struct {
	Limit  int           // Request queues only the first Limit companies by CUI; 0 for all
	MaxAge time.Duration // Request queues again the companies answered longer ago; 0 keeps every answer
}

// Addresses are ANAF's addresses of a company. FiscalDomicile is nil when it is the seat.
type Addresses struct {
	Seat           *address.Address
	FiscalDomicile *address.Address
}

// Read sets each company's ANAF fields from the newest answer about it, and returns ANAF's
// addresses of each company, in the order of companies.
func Read(ctx context.Context, consumerDB *sqlx.DB, companies []repository.Company) ([]Addresses, error) {
	readStarted := time.Now()
	records, err := readRecords(ctx, consumerDB)
	if err != nil {
		return nil, fmt.Errorf("read the answers: %w", err)
	}
	fmt.Printf("    %d answers about companies, read in %v\n", len(records), time.Since(readStarted).Round(time.Millisecond))
	missing := 0
	for _, company := range companies {
		if _, ok := records[company.CUI]; !ok {
			missing++
		}
	}
	if missing > 0 {
		fmt.Printf("    %d companies without an answer get no status: `pipeline anaf` (make pipeline-anaf) queues them\n", missing)
	}
	return apply(companies, records), nil
}

// answersQuery reads every answer about each company, as the anaf.taxpayers view does, but
// without the view's sort to keep the newest: sorting about a million answers needs more
// temporary disk than the consumer project has. readRecords keeps the newest itself.
const answersQuery = `
	select answer.cui, answers.asked_at, answer.taxpayer
	from anaf.answers answers,
	  lateral (
	    select (found->'date_generale'->>'cui')::bigint, found from jsonb_array_elements(answers.body->'found') found
	    union all
	    select (not_found #>> '{}')::bigint, null from jsonb_array_elements(answers.body->'notFound') not_found
	  ) answer(cui, taxpayer)`

func readRecords(ctx context.Context, consumerDB *sqlx.DB) (map[int32]record, error) {
	rows, err := consumerDB.QueryContext(ctx, answersQuery)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	records := map[int32]record{}
	newestAskedAt := map[int32]time.Time{}
	for rows.Next() {
		var cui int32
		var askedAt time.Time
		var taxpayer []byte
		if err := rows.Scan(&cui, &askedAt, &taxpayer); err != nil {
			return nil, err
		}
		if previous, seen := newestAskedAt[cui]; seen && !askedAt.After(previous) {
			continue
		}
		newestAskedAt[cui] = askedAt
		if records[cui], err = rowRecord(taxpayer, askedAt); err != nil {
			return nil, fmt.Errorf("CUI %d: %w", cui, err)
		}
	}
	return records, rows.Err()
}

// Request queues the companies without a recent enough answer for the consumer project, which
// asks ANAF about 100 of them a request, about one request a second, 13 minutes of every 15.
func Request(ctx context.Context, consumerDB *sqlx.DB, companies []repository.Company, options Options) error {
	cuis := requestedCUIs(companies, options.Limit)
	var answeredSince *time.Time
	if options.MaxAge > 0 {
		since := time.Now().Add(-options.MaxAge)
		answeredSince = &since
	}
	var queued, waiting int64
	err := consumerDB.QueryRowContext(ctx,
		"select anaf.request_taxpayers($1, coalesce($2::timestamptz, '-infinity')), (select count(*) from anaf.queue where tries < 5)",
		cuis, answeredSince).Scan(&queued, &waiting)
	if err != nil {
		return err
	}
	fmt.Printf("    %d companies queued; %d waiting in all, answered in about %v\n", queued, waiting, answerTime(waiting))
	return nil
}

// requestedCUIs returns the companies' CUIs in order, the first limit of them when limit > 0.
func requestedCUIs(companies []repository.Company, limit int) []int64 {
	cuis := make([]int64, len(companies))
	for i, company := range companies {
		cuis[i] = int64(company.CUI)
	}
	slices.Sort(cuis)
	if limit > 0 && len(cuis) > limit {
		fmt.Printf("    -anaf-limit %d: only the first %d companies by CUI, of %d\n", limit, limit, len(cuis))
		cuis = cuis[:limit]
	}
	return cuis
}

// answerTime is how long the consumer takes: 100 companies a request, 1.1 s apart, 13 minutes of every 15.
func answerTime(companyCount int64) time.Duration {
	requests := (companyCount + 99) / 100
	return (time.Duration(requests) * 1100 * time.Millisecond * 15 / 13).Round(time.Second)
}

// Package tax_payers reads ANAF's taxpayer answers from the three consumer projects (shards)
// and sets on each company its VAT and fiscal status and the dates they changed, current CAEN
// code, postal code and fiscal domicile. It also returns ANAF's addresses of each company for the geocoder. The shards ask
// ANAF themselves (consumer/ask-anaf.ts); Request only queues each company in its shard.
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

// Read sets each company's ANAF fields from the newest answer about it, read from every
// consumer shard in turn, and returns ANAF's addresses of each company, in the order of companies.
func Read(ctx context.Context, shards []*sqlx.DB, companies []repository.Company) ([]Addresses, error) {
	readStarted := time.Now()
	records := map[int32]record{}
	for i, shard := range shards {
		if err := readRecords(ctx, shard, records); err != nil {
			return nil, fmt.Errorf("read the answers of shard %d: %w", i+1, err)
		}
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

// taxpayersQuery reads the columns of anaf.taxpayers the pipeline uses, nulls as "" and false.
// A company is dated by ANAF's answer, else by the day it was asked in ANAF's time zone.
const taxpayersQuery = `
	select cui, found,
	  to_char(coalesce(data, (asked_at at time zone 'Europe/Bucharest')::date), 'YYYY-MM-DD') checked_on,
	  coalesce(adresa, '') adresa, coalesce(stare_inregistrare, '') stare_inregistrare,
	  coalesce(cod_caen, '') cod_caen, coalesce(forma_de_proprietate, '') forma_de_proprietate,
	  coalesce(scp_tva, false) scp_tva, coalesce(status_tva_incasare, false) status_tva_incasare,
	  coalesce(status_inactivi, false) status_inactivi, coalesce(status_ro_e_factura, false) status_ro_e_factura,
	  coalesce(to_char(data_inactivare, 'YYYY-MM-DD'), '') data_inactivare,
	  coalesce(to_char(data_reactivare, 'YYYY-MM-DD'), '') data_reactivare,
	  coalesce(to_char(data_inreg_reg_ro_e_factura, 'YYYY-MM-DD'), '') data_inreg_reg_ro_e_factura,
	  coalesce(to_char(data_inceput_tva_inc, 'YYYY-MM-DD'), '') data_inceput_tva_inc,
	  coalesce(to_char(data_sfarsit_tva_inc, 'YYYY-MM-DD'), '') data_sfarsit_tva_inc,
	  coalesce(sdenumire_judet, '') sdenumire_judet, coalesce(sdenumire_localitate, '') sdenumire_localitate,
	  coalesce(sdenumire_strada, '') sdenumire_strada, coalesce(snumar_strada, '') snumar_strada,
	  coalesce(scod_postal, '') scod_postal,
	  coalesce(ddenumire_judet, '') ddenumire_judet, coalesce(ddenumire_localitate, '') ddenumire_localitate,
	  coalesce(ddenumire_strada, '') ddenumire_strada, coalesce(dnumar_strada, '') dnumar_strada,
	  coalesce(dcod_postal, '') dcod_postal
	from anaf.taxpayers`

const vatPeriodsQuery = `
	select cui, to_char(data_inceput_scp_tva, 'YYYY-MM-DD'), coalesce(to_char(data_sfarsit_scp_tva, 'YYYY-MM-DD'), '')
	from anaf.vat_periods
	where data_inceput_scp_tva is not null
	order by cui, position`

// readRecords adds to records the companies of one shard, with their VAT periods.
func readRecords(ctx context.Context, shard sqlx.QueryerContext, records map[int32]record) error {
	rows, err := shard.QueryxContext(ctx, taxpayersQuery)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var row taxpayerRow
		if err := rows.StructScan(&row); err != nil {
			return err
		}
		records[int32(row.CUI)] = newRecord(&row)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	periodRows, err := shard.QueryxContext(ctx, vatPeriodsQuery)
	if err != nil {
		return err
	}
	defer periodRows.Close()
	for periodRows.Next() {
		var cui int32
		var period repository.DateRange
		if err := periodRows.Scan(&cui, &period.From, &period.To); err != nil {
			return err
		}
		if cuiRecord, ok := records[cui]; ok {
			cuiRecord.vatPeriods = append(cuiRecord.vatPeriods, period)
			records[cui] = cuiRecord
		}
	}
	return periodRows.Err()
}

// Request queues, each in its shard, the companies without a recent enough answer. Each shard
// asks ANAF about 100 of them a request, about one request a second, 13 minutes of every 15.
func Request(ctx context.Context, shards []*sqlx.DB, companies []repository.Company, options Options) error {
	var answeredSince *time.Time
	if options.MaxAge > 0 {
		since := time.Now().Add(-options.MaxAge)
		answeredSince = &since
	}
	for i, cuis := range shardCUIs(requestedCUIs(companies, options.Limit), len(shards)) {
		var queued, waiting int64
		err := shards[i].QueryRowContext(ctx,
			"select anaf.request_taxpayers($1, coalesce($2::timestamptz, '-infinity')), (select count(*) from anaf.queue where tries < 5)",
			cuis, answeredSince).Scan(&queued, &waiting)
		if err != nil {
			return fmt.Errorf("shard %d: %w", i+1, err)
		}
		fmt.Printf("    shard %d: %d companies queued; %d waiting in all, %s\n", i+1, queued, waiting, askRuns(i+1, waiting))
	}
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

// shardCUIs splits cuis over shardCount shards: a company's shard is cui % shardCount.
func shardCUIs(cuis []int64, shardCount int) [][]int64 {
	shards := make([][]int64, shardCount)
	for _, cui := range cuis {
		shard := cui % int64(shardCount)
		shards[shard] = append(shards[shard], cui)
	}
	return shards
}

// askRuns says how many 13-minute runs, one every 15 minutes, a shard needs for its waiting
// companies: 100 a request, 1.1 s apart.
func askRuns(shard int, waiting int64) string {
	if waiting == 0 {
		return "nothing to ask"
	}
	requests := (waiting + 99) / 100
	asking := time.Duration(requests) * 1100 * time.Millisecond
	runs := (asking + 13*time.Minute - 1) / (13 * time.Minute)
	return fmt.Sprintf("about %v of asking: %d run(s), one every 15 minutes, or make anaf-ask SHARD=%d to start one now", asking.Round(time.Second), runs, shard)
}

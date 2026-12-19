// Package pipeline rebuilds the companies table and the map snapshots from the public
// sources, for each year the map shows, in these steps (see README.md):
//
//	import    1. read companies         the register, its yearly dumps and the financial
//	                                    statements (sources/)
//	          2. read taxpayer status   ANAF's answers, from the three consumer shards
//	                                    (sources/tax_payers/); only with -anaf
//	          3. load map               OSM's boundaries, streets and houses (sources/osm/),
//	                                    indexed by UAT (places/), and Overture's places (overture/)
//	          4. place companies        each company's address on the map, and its address
//	                                    in each past year (geocode/)
//	          5. store companies        recreate the companies project's companies table
//	                                    with them, and their past names and seats (../repository)
//	          6. store filters          the map project's copy of the filter columns, a row
//	                                    per company and year (../repository)
//	snapshot  7. publish snapshots      each year's locations, written and uploaded (snapshot/)
//	anaf      1. read companies, 2. queue those without an answer, each in its consumer
//	          shard, which asks ANAF about them every 15 minutes (about 1.5 hours for every company)
package pipeline

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/overture"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/places"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/snapshot"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/sources"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/sources/tax_payers"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

type Options struct {
	ONRCPath          string // ONRC register, od_firme.csv
	ONRCDumpsDir      string // the register's yearly dumps, <year>/*cu_sediu*.csv, for the past years
	FinancialsDir     string // ANAF financial statements, *AN<year>.txt
	FirstYear         int16  // the first year the map shows; 0 for only the latest
	OSMPath           string // OpenStreetMap extract of Romania, .osm.pbf
	OverturePath      string // Overture Maps places of Romania, from `make overture`; left out when missing
	Taxpayers         tax_payers.Options
	WithANAF          bool       // -anaf: read ANAF's taxpayer status from the consumer shards
	ConsumerDBs       []*sqlx.DB // the consumer shards' databases, a company's at cui % 3, for -anaf and `pipeline anaf`
	GeocodeReportPath string     // per-company geocoding report, "" for none
	SnapshotPath      string
	SnapshotStorage   snapshot.Storage // nil: the snapshot is only written to SnapshotPath
	DryRun            bool             // place the companies and report, without a database (the repository may be nil)
}

// Step is one step of the pipeline.
type Step struct {
	label  string
	action func(ctx context.Context) error
}

// Import returns the steps that recreate the companies table from the sources. The
// sources change once a year, so the table is recreated from them each time. A dry run
// stops before the table.
func Import(repo *repository.Repository, options Options) []Step {
	var companies []repository.Company
	var pastYears []repository.CompanyYear
	var anafAddresses []tax_payers.Addresses
	var placesIndex *places.Index
	var overturePlaces overture.Places
	importSteps := []Step{readCompanies(&companies, &pastYears, options)}
	if !options.WithANAF {
		fmt.Println("ANAF's taxpayer status is left out: -anaf reads it from the consumer shards, which `pipeline anaf` fills")
	} else {
		importSteps = append(importSteps, Step{"read taxpayer status", func(ctx context.Context) (err error) {
			anafAddresses, err = tax_payers.Read(ctx, options.ConsumerDBs, companies)
			return err
		}})
	}
	importSteps = append(importSteps,
		Step{"load map", func(context.Context) (err error) {
			if placesIndex, err = places.Load(options.OSMPath); err != nil {
				return err
			}
			overturePlaces, err = overture.Load(options.OverturePath)
			return err
		}},
		Step{"place companies", func(context.Context) error {
			if err := geocode.Locate(placesIndex, overturePlaces, companies, anafAddresses, options.GeocodeReportPath); err != nil {
				return err
			}
			geocode.LocateYears(placesIndex, companies, pastYears)
			return nil
		}},
	)
	if options.DryRun {
		return importSteps
	}
	return append(importSteps,
		Step{"store companies", func(ctx context.Context) error {
			return repo.RecreateCompanies(ctx, companies, pastYears)
		}},
		Step{"store filters", func(ctx context.Context) error {
			return repo.RecreateCompanyFilters(ctx, companies, pastYears)
		}},
	)
}

// Taxpayers returns the steps of `pipeline anaf`, which need only the consumer shards.
func Taxpayers(options Options) []Step {
	var companies []repository.Company
	return []Step{
		readCompanies(&companies, nil, options),
		{"queue for ANAF", func(ctx context.Context) error {
			return tax_payers.Request(ctx, options.ConsumerDBs, companies, options.Taxpayers)
		}},
	}
}

// readCompanies reads the companies of every year the map shows, and their past years
// unless pastYears is nil.
func readCompanies(companies *[]repository.Company, pastYears *[]repository.CompanyYear, options Options) Step {
	return Step{"read companies", func(context.Context) (err error) {
		if pastYears == nil {
			*companies, _, err = sources.ReadCompanies(options.ONRCPath, options.FinancialsDir, "", options.FirstYear)
			return err
		}
		*companies, *pastYears, err = sources.ReadCompanies(options.ONRCPath, options.FinancialsDir, options.ONRCDumpsDir, options.FirstYear)
		return err
	}}
}

// Snapshot returns the step that shows the filter copy on the web app's map: the filters
// read the same copy, so the two agree.
func Snapshot(repo *repository.Repository, options Options) []Step {
	return []Step{
		{"publish snapshots", func(ctx context.Context) error {
			return snapshot.Publish(ctx, repo, options.SnapshotPath, options.SnapshotStorage)
		}},
	}
}

// Run runs the steps in order and stops at the first that fails.
func Run(ctx context.Context, steps ...Step) error {
	for i, step := range steps {
		stepStarted := time.Now()
		fmt.Printf("==> %d/%d %s\n", i+1, len(steps), step.label)
		if err := step.action(ctx); err != nil {
			return fmt.Errorf("%s: %w", step.label, err)
		}
		fmt.Printf("    %s finished in %v\n", step.label, time.Since(stepStarted).Round(time.Millisecond))
	}
	return nil
}

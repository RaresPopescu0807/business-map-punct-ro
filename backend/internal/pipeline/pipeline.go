// Package pipeline rebuilds the companies table and the map snapshot from the public
// sources, in these steps (see README.md):
//
//	import    1. read companies         the register and the financial statements (sources/)
//	          2. read taxpayer status   ANAF's answers, from the consumer project
//	                                    (sources/tax_payers/); only with -anaf
//	          3. load map               OSM's boundaries, streets and houses (sources/osm/),
//	                                    indexed by UAT (places/)
//	          4. place companies        each company's address on the map (geocode/)
//	          5. store companies        recreate the companies table with them (../repository)
//	snapshot  6. refresh filters        the web app's copy of the filter columns (../repository)
//	          7. publish snapshot       the map's locations, written and uploaded (snapshot/)
//	anaf      1. read companies, 2. queue those without an answer for the consumer
//	          project, which asks ANAF about them (nearly four hours the first time)
package pipeline

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/places"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/snapshot"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/sources"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/sources/tax_payers"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

type Options struct {
	ONRCPath          string // ONRC register, od_firme.csv
	FinancialsDir     string // ANAF financial statements, *AN<year>.txt
	OSMPath           string // OpenStreetMap extract of Romania, .osm.pbf
	Taxpayers         tax_payers.Options
	WithANAF          bool     // -anaf: read ANAF's taxpayer status from the consumer project
	ConsumerDB        *sqlx.DB // the consumer project's database, for -anaf and `pipeline anaf`
	GeocodeReportPath string   // per-company geocoding report, "" for none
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
	var anafAddresses []tax_payers.Addresses
	var placesIndex *places.Index
	importSteps := []Step{readCompanies(&companies, options)}
	if !options.WithANAF {
		fmt.Println("ANAF's taxpayer status is left out: -anaf reads it from the consumer project, which `pipeline anaf` fills")
	} else {
		importSteps = append(importSteps, Step{"read taxpayer status", func(ctx context.Context) (err error) {
			anafAddresses, err = tax_payers.Read(ctx, options.ConsumerDB, companies)
			return err
		}})
	}
	importSteps = append(importSteps,
		Step{"load map", func(context.Context) (err error) {
			placesIndex, err = places.Load(options.OSMPath)
			return err
		}},
		Step{"place companies", func(context.Context) error {
			return geocode.Locate(placesIndex, companies, anafAddresses, options.GeocodeReportPath)
		}},
	)
	if options.DryRun {
		return importSteps
	}
	return append(importSteps, Step{"store companies", func(ctx context.Context) error {
		return repo.RecreateCompanies(ctx, companies)
	}})
}

// Taxpayers returns the steps of `pipeline anaf`, which need only the consumer project.
func Taxpayers(options Options) []Step {
	var companies []repository.Company
	return []Step{
		readCompanies(&companies, options),
		{"queue for ANAF", func(ctx context.Context) error {
			return tax_payers.Request(ctx, options.ConsumerDB, companies, options.Taxpayers)
		}},
	}
}

func readCompanies(companies *[]repository.Company, options Options) Step {
	return Step{"read companies", func(context.Context) (err error) {
		*companies, err = sources.ReadCompanies(options.ONRCPath, options.FinancialsDir)
		return err
	}}
}

// Snapshot returns the steps that show the companies table on the web app's map and
// filters. Both are read from the same filter copy, so they agree.
func Snapshot(repo *repository.Repository, options Options) []Step {
	return []Step{
		{"refresh filters", repo.RefreshCompanyFilters},
		{"publish snapshot", func(ctx context.Context) error {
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

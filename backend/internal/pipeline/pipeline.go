// Package pipeline rebuilds the companies table and the map snapshot from the public
// sources, in these steps (see README.md):
//
//	import    1. read companies    the register and the financial statements (sources/)
//	          2. load map          OSM's boundaries, streets and houses (sources/osm/),
//	                               indexed by UAT (places/)
//	          3. place companies   each company's address on the map (geocode/)
//	          4. store companies   recreate the companies table with them (../repository)
//	snapshot  5. refresh filters   the web app's copy of the filter columns (../repository)
//	          6. publish snapshot  the map's locations, written and uploaded (snapshot/)
package pipeline

import (
	"context"
	"fmt"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/places"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/snapshot"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/sources"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

type Options struct {
	ONRCPath          string // ONRC register, od_firme.csv
	FinancialsDir     string // ANAF financial statements, *AN<year>.txt
	OSMPath           string // OpenStreetMap extract of Romania, .osm.pbf
	GeocodeReportPath string // per-company geocoding report, "" for none
	SnapshotPath      string
	SnapshotStorage   snapshot.Storage
	DryRun            bool // place the companies and report, without a database (the repository may be nil)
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
	var placesIndex *places.Index
	importSteps := []Step{
		{"read companies", func(context.Context) (err error) {
			companies, err = sources.ReadCompanies(options.ONRCPath, options.FinancialsDir)
			return err
		}},
		{"load map", func(context.Context) (err error) {
			placesIndex, err = places.Load(options.OSMPath)
			return err
		}},
		{"place companies", func(context.Context) error {
			return geocode.Locate(placesIndex, companies, options.GeocodeReportPath)
		}},
	}
	if options.DryRun {
		return importSteps
	}
	return append(importSteps, Step{"store companies", func(ctx context.Context) error {
		return repo.RecreateCompanies(ctx, companies)
	}})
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

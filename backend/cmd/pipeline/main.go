// Command pipeline rebuilds the companies table and the map snapshot:
//
//	pipeline import    read the ONRC register, its yearly dumps and ANAF financial statements
//	                   from FIRST_YEAR on (and, with -anaf, ANAF's taxpayer status from the
//	                   consumer shards), place the companies on the map from their address
//	                   in each year and OpenStreetMap, and recreate the companies table (in
//	                   the companies project) and the web app's filters (in the map project)
//	pipeline snapshot  rebuild the map snapshot of each year and upload them to storage
//	pipeline all       import and snapshot in sequence
//	pipeline anaf      queue each company in its consumer shard, which asks ANAF about it
//
// The steps of each command are listed in internal/pipeline. Input and output paths come
// from the environment (see internal/config).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/jmoiron/sqlx"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/config"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/db"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/snapshot"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := runCommand(ctx, config.LoadConfig(), os.Args[1], os.Args[2:])
	cancel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "pipeline %s: %v\n", os.Args[1], err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: pipeline <command> [flags]

commands:
  import     load and place the companies, and recreate the companies table and filters
  snapshot   rebuild the map snapshot of each year and upload them
  all        import and snapshot in sequence
  anaf       queue each company in its consumer shard, which asks ANAF about it

run "pipeline <command> -h" for the flags of a command`)
}

func runCommand(ctx context.Context, configuration *config.Config, command string, commandArgs []string) error {
	commandFlags := flag.NewFlagSet(command, flag.ExitOnError)
	pipelineOptions := pipeline.Options{
		ONRCPath: configuration.ONRCPath, ONRCDumpsDir: configuration.ONRCDumpsDir, FinancialsDir: configuration.FinancialsDir,
		FirstYear: configuration.FirstYear, OSMPath: configuration.OSMPath, OverturePath: configuration.OverturePath,
		GeocodeReportPath: configuration.GeocodeReportPath, SnapshotPath: configuration.SnapshotPath,
	}
	if configuration.S3AccessKeyID != "" {
		pipelineOptions.SnapshotStorage = snapshot.S3Storage{
			Endpoint: configuration.S3Endpoint, Region: configuration.S3Region,
			AccessKeyID: configuration.S3AccessKeyID, SecretAccessKey: configuration.S3SecretAccessKey,
		}
	}
	switch command {
	case "import", "all":
		commandFlags.BoolVar(&pipelineOptions.DryRun, "dry-run", false, "place the companies and report, without writing them")
		commandFlags.StringVar(&pipelineOptions.GeocodeReportPath, "report", pipelineOptions.GeocodeReportPath, `per-company CSV report, "" for none`)
		commandFlags.BoolVar(&pipelineOptions.WithANAF, "anaf", false, "also read ANAF's taxpayer status from the consumer shards")
	case "anaf":
		commandFlags.IntVar(&pipelineOptions.Taxpayers.Limit, "anaf-limit", 0, "queue only the first this many companies by CUI, 0 for all")
		commandFlags.DurationVar(&pipelineOptions.Taxpayers.MaxAge, "anaf-max-age", 0, "queue again the companies answered longer ago, e.g. 720h; 0 keeps every answer")
	case "snapshot":
	default:
		usage()
		return fmt.Errorf("unknown command %q", command)
	}
	_ = commandFlags.Parse(commandArgs)

	if command == "anaf" || pipelineOptions.WithANAF {
		for i, consumerURL := range configuration.ConsumerDatabaseURLs {
			if consumerURL == "" {
				return fmt.Errorf("DATABASE_URL_CONSUMER_%d is not set", i+1)
			}
			consumerDB, err := db.Open(ctx, consumerURL)
			if err != nil {
				return fmt.Errorf("consumer shard %d: %w", i+1, err)
			}
			defer consumerDB.Close()
			pipelineOptions.ConsumerDBs = append(pipelineOptions.ConsumerDBs, consumerDB)
		}
	}
	if command == "anaf" {
		return pipeline.Run(ctx, pipeline.Taxpayers(pipelineOptions)...)
	}
	if pipelineOptions.DryRun {
		// A dry run writes no database and no snapshot; with -anaf it reads the consumer shards.
		if err := pipeline.Run(ctx, pipeline.Import(nil, pipelineOptions)...); err != nil {
			return err
		}
		fmt.Println("dry run: nothing written")
		return nil
	}
	if configuration.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL_UNPOOLED is not set in neon/.env")
	}
	database, err := db.Open(ctx, configuration.DatabaseURL)
	if err != nil {
		return err
	}
	defer database.Close()
	// The snapshot reads only the map project.
	var companiesDB *sqlx.DB
	if command != "snapshot" {
		if configuration.CompaniesDatabaseURL == "" {
			return fmt.Errorf("DATABASE_URL_COMPANIES is not set")
		}
		if companiesDB, err = db.Open(ctx, configuration.CompaniesDatabaseURL); err != nil {
			return err
		}
		defer companiesDB.Close()
	}

	repo := repository.New(database, companiesDB)
	// Build only this command's steps: Import prints what it leaves out.
	var steps []pipeline.Step
	switch command {
	case "import":
		steps = pipeline.Import(repo, pipelineOptions)
	case "snapshot":
		steps = pipeline.Snapshot(repo, pipelineOptions)
	case "all":
		steps = append(pipeline.Import(repo, pipelineOptions), pipeline.Snapshot(repo, pipelineOptions)...)
	}
	return pipeline.Run(ctx, steps...)
}

// Command pipeline rebuilds the companies table and the map snapshot:
//
//	pipeline import    read the ONRC register and ANAF financial statements, place the
//	                   companies on the map from their address and OpenStreetMap, and
//	                   recreate the companies table with them
//	pipeline snapshot  refresh the web app's filters, rebuild the map snapshot and upload
//	                   it to Supabase Storage
//	pipeline all       import and snapshot in sequence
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
  import     load and place the companies, and recreate the companies table with them
  snapshot   refresh the filters, rebuild the map snapshot and upload it
  all        import and snapshot in sequence

run "pipeline <command> -h" for the flags of a command`)
}

func runCommand(ctx context.Context, configuration *config.Config, command string, commandArgs []string) error {
	commandFlags := flag.NewFlagSet(command, flag.ExitOnError)
	pipelineOptions := pipeline.Options{
		ONRCPath: configuration.ONRCPath, FinancialsDir: configuration.FinancialsDir, OSMPath: configuration.OSMPath,
		GeocodeReportPath: configuration.GeocodeReportPath, SnapshotPath: configuration.SnapshotPath,
		SnapshotStorage: snapshot.Storage{ProjectURL: configuration.SupabaseURL, SecretKey: configuration.SupabaseSecretKey},
	}

	switch command {
	case "import", "all":
		commandFlags.BoolVar(&pipelineOptions.DryRun, "dry-run", false, "place the companies and report, without writing them")
		commandFlags.StringVar(&pipelineOptions.GeocodeReportPath, "report", pipelineOptions.GeocodeReportPath, `per-company CSV report, "" for none`)
	case "snapshot":
	default:
		usage()
		return fmt.Errorf("unknown command %q", command)
	}
	_ = commandFlags.Parse(commandArgs)

	if pipelineOptions.DryRun {
		// A dry run touches no database, and writes no snapshot either.
		if err := pipeline.Run(ctx, pipeline.Import(nil, pipelineOptions)...); err != nil {
			return err
		}
		fmt.Println("dry run: nothing written")
		return nil
	}
	if configuration.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is not set")
	}
	database, err := db.Open(ctx, configuration.DatabaseURL)
	if err != nil {
		return err
	}
	defer database.Close()

	repo := repository.New(database)
	stepsByCommand := map[string][]pipeline.Step{
		"import":   pipeline.Import(repo, pipelineOptions),
		"snapshot": pipeline.Snapshot(repo, pipelineOptions),
		"all":      append(pipeline.Import(repo, pipelineOptions), pipeline.Snapshot(repo, pipelineOptions)...),
	}
	return pipeline.Run(ctx, stepsByCommand[command]...)
}

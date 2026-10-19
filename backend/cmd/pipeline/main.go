package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/config"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/boundaries"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/ingest"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/refinement/geocode"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/refinement/snapshot"
)

func main() {
	actionFlag := flag.String("action", "", "Pipeline action to execute: boundaries | geocode | snapshot | ingest | all")
	pbfFlag := flag.String("pbf", "data/romania-latest.osm.pbf", "Path to OSM PBF file")
	boundariesOutFlag := flag.String("boundaries-out", "data/county_boundaries.json", "Path to output county boundaries JSON")
	cacheOutFlag := flag.String("cache-out", "data/snapshot_cache.bin.gz", "Path to snapshot cache file")
	limitFlag := flag.Int64("limit", 0, "Max companies to process (0 = unlimited)")
	financialsOnlyFlag := flag.Bool("financials-only", true, "Import only companies with balance sheets")
	allFlag := flag.Bool("all", false, "Import all ONRC records")
	dryRunFlag := flag.Bool("dry-run", false, "Simulate without database writes")
	batchSizeFlag := flag.Int("batch-size", 2500, "Database batch size")

	flag.Parse()

	if *actionFlag == "" {
		fmt.Println("Usage: go run ./cmd/pipeline -action=<action>")
		fmt.Println("\nAvailable actions:")
		fmt.Println("  -action=boundaries   # Extract 42 official county polygons from PBF -> data/county_boundaries.json")
		fmt.Println("  -action=geocode      # Run High-Precision Multi-Tier OSM Geocoder & Migrate to Supabase")
		fmt.Println("  -action=snapshot     # Rebuild compact binary cache -> data/snapshot_cache.bin.gz")
		fmt.Println("  -action=ingest       # Ingest raw ONRC and ANAF financial statements")
		fmt.Println("  -action=all          # Run all steps sequentially (boundaries -> geocode -> snapshot)")
		os.Exit(1)
	}

	cfg := config.LoadConfig()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	dbPool := NewDBPoolProvider(ctx, cfg.DatabaseURL)
	defer dbPool.Close()

	switch *actionFlag {
	case "boundaries":
		if err := boundaries.Run(*pbfFlag, *boundariesOutFlag); err != nil {
			log.Fatalf("❌ Boundaries error: %v", err)
		}
	case "snapshot":
		if err := snapshot.Run(ctx, dbPool.Pool(), *cacheOutFlag); err != nil {
			log.Fatalf("❌ Snapshot error: %v", err)
		}
	case "geocode":
		if err := geocode.Run(ctx, dbPool.Pool(), *pbfFlag, *limitFlag, *dryRunFlag, *allFlag, *batchSizeFlag); err != nil {
			log.Fatalf("❌ Geocode error: %v", err)
		}
	case "ingest":
		if err := ingest.Run(ctx, cfg, *limitFlag, *financialsOnlyFlag, *allFlag, *dryRunFlag, *batchSizeFlag); err != nil {
			log.Fatalf("❌ Ingest error: %v", err)
		}
	case "baseline-migrations":
		sql := `
			CREATE SCHEMA IF NOT EXISTS supabase_migrations;
			CREATE TABLE IF NOT EXISTS supabase_migrations.schema_migrations (
				version text NOT NULL PRIMARY KEY,
				statements text[],
				name text
			);
			DELETE FROM supabase_migrations.schema_migrations WHERE version > '20260928000002';
			INSERT INTO supabase_migrations.schema_migrations (version, name) VALUES
			('20260928000001', 'core_schema'),
			('20260928000002', 'seed_caen_codes')
			ON CONFLICT (version) DO NOTHING;
		`
		if _, err := dbPool.Pool().Exec(ctx, sql); err != nil {
			log.Fatalf("❌ Baseline error: %v", err)
		}
		fmt.Println("✅ Successfully recorded squashed baseline migrations (20260928000001 & 20260928000002) in Supabase!")
	case "all":
		if err := boundaries.Run(*pbfFlag, *boundariesOutFlag); err != nil {
			log.Fatalf("❌ Boundaries error: %v", err)
		}
		if err := geocode.Run(ctx, dbPool.Pool(), *pbfFlag, *limitFlag, *dryRunFlag, *allFlag, *batchSizeFlag); err != nil {
			log.Fatalf("❌ Geocode error: %v", err)
		}
		if err := snapshot.Run(ctx, dbPool.Pool(), *cacheOutFlag); err != nil {
			log.Fatalf("❌ Snapshot error: %v", err)
		}
	default:
		log.Fatalf("Unknown action: %s. Use: boundaries | geocode | snapshot | ingest | all", *actionFlag)
	}
}

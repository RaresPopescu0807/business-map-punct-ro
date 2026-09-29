package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/config"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/db"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geocoder"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/models"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/parser"
)

func main() {
	limitFlag := flag.Int64("limit", 0, "Maximum number of companies to import (0 for unlimited)")
	batchSizeFlag := flag.Int("batch-size", 2500, "Database batch size for pgx.CopyFrom")
	dryRunFlag := flag.Bool("dry-run", false, "Simulate ingestion without writing to database")
	allFlag := flag.Bool("all", false, "Import all ONRC records, including inactive/struck-off companies")
	flag.Parse()

	cfg := config.LoadConfig()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	fmt.Println("==================================================")
	fmt.Println("🚀 Romanian Business Map - Data Ingestion Pipeline")
	fmt.Println("==================================================")
	fmt.Printf("• Financials Directory: %s\n", cfg.FinancialsDir)
	fmt.Printf("• ONRC File:           %s\n", cfg.ONRCPath)
	fmt.Printf("• Localities File:      %s\n", cfg.LocalitatiPath)
	fmt.Printf("• Dry Run Mode:         %v\n", *dryRunFlag)
	if *limitFlag > 0 {
		fmt.Printf("• Limit:                %d records\n", *limitFlag)
	}
	fmt.Println("--------------------------------------------------")

	// Step 1: Load Geocoder
	fmt.Print("📍 Loading Romanian localities database... ")
	t0 := time.Now()
	geo, err := geocoder.NewLocalitatiGeocoder(cfg.LocalitatiPath)
	if err != nil {
		log.Fatalf("\n❌ Failed to load localities: %v", err)
	}
	fmt.Printf("Done in %v\n", time.Since(t0).Round(time.Millisecond))

	// Step 2: Load Financials
	fmt.Print("📊 Ingesting 2025 financial statements (ANAF)... ")
	t0 = time.Now()
	financials, err := parser.LoadFinancials(cfg.FinancialsDir)
	if err != nil {
		log.Fatalf("\n❌ Failed to load financials: %v", err)
	}
	fmt.Printf("Loaded %d companies with balance sheets in %v\n", len(financials), time.Since(t0).Round(time.Millisecond))

	// Step 3: Database Loader Setup
	var loader *db.CompanyLoader
	if !*dryRunFlag {
		if cfg.DatabaseURL == "" || cfg.DatabaseURL == "postgresql://postgres.gxmrkdgnnonbomjsrvmk:[YOUR-PASSWORD]@aws-0-eu-central-1.pooler.supabase.com:6543/postgres" {
			log.Fatalf("❌ DATABASE_URL is not configured with a valid password. Set DATABASE_URL in .env or run with --dry-run")
		}

		fmt.Print("🔌 Connecting to Supabase PostgreSQL... ")
		loader, err = db.NewCompanyLoader(ctx, cfg.DatabaseURL, *batchSizeFlag)
		if err != nil {
			log.Fatalf("\n❌ Database connection failed: %v", err)
		}
		defer loader.Close()
		fmt.Println("Connected!")
	}

	// Step 4: Stream ONRC records and join
	fmt.Println("⚡ Streaming and joining ONRC records...")
	startTime := time.Now()
	lastReport := time.Now()

	opts := parser.ONRCStreamOptions{
		FilterActiveOnly: !*allFlag,
	}

	var processedCount int64
	var geocodedCount int64
	var financialCount int64
	var pfaCount int64

	handler := func(comp *models.Company) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		processedCount++

		if comp.Latitude != nil && comp.Longitude != nil {
			geocodedCount++
		}
		if comp.HasFinancials {
			financialCount++
		}
		if comp.FormaJuridica == "PFA" || comp.FormaJuridica == "II" || comp.FormaJuridica == "IF" {
			pfaCount++
		}

		if loader != nil {
			if err := loader.Add(ctx, comp); err != nil {
				return err
			}
		}

		if time.Since(lastReport) >= 2*time.Second {
			elapsed := time.Since(startTime).Seconds()
			rate := float64(processedCount) / elapsed
			fmt.Printf("   ⏳ Processed: %d | Financials: %d | PFAs: %d | Geocoded: %.1f%% (%.0f rec/s)\n",
				processedCount,
				financialCount,
				pfaCount,
				float64(geocodedCount)/float64(processedCount)*100,
				rate,
			)
			lastReport = time.Now()
		}

		if *limitFlag > 0 && processedCount >= *limitFlag {
			return fmt.Errorf("LIMIT_REACHED")
		}

		return nil
	}

	totalRead, matched, err := parser.StreamONRC(cfg.ONRCPath, financials, geo, opts, handler)
	if err != nil && !strings.Contains(err.Error(), "LIMIT_REACHED") {
		log.Fatalf("\n❌ ONRC stream error: %v", err)
	}

	// Final flush
	if loader != nil {
		fmt.Print("💾 Flushing remaining records to database... ")
		if err := loader.Flush(ctx); err != nil {
			log.Fatalf("Flush error: %v", err)
		}
		fmt.Println("Done!")
	}

	totalDuration := time.Since(startTime)
	fmt.Println("--------------------------------------------------")
	fmt.Println("✅ Pipeline Execution Summary:")
	fmt.Printf("• Total ONRC lines read:   %d\n", totalRead)
	fmt.Printf("• Total companies imported: %d\n", matched)
	fmt.Printf("• With 2025 Financials:    %d\n", financialCount)
	fmt.Printf("• Active PFAs / IIs:       %d\n", pfaCount)
	fmt.Printf("• Successfully Geocoded:   %d (%.1f%%)\n", geocodedCount, float64(geocodedCount)/float64(processedCount)*100)
	if loader != nil {
		fmt.Printf("• Rows saved in Supabase:  %d\n", loader.TotalSaved())
	}
	fmt.Printf("• Total Time:              %v\n", totalDuration.Round(time.Millisecond))
	if totalDuration.Seconds() > 0 {
		fmt.Printf("• Average Speed:           %.0f records/second\n", float64(processedCount)/totalDuration.Seconds())
	}
	fmt.Println("==================================================")
}

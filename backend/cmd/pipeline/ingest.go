package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/config"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/db"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geocoder"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/models"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/parser"
)

func RunIngest(ctx context.Context, cfg *config.Config, limit int64, financialsOnly, all, dryRun bool, batchSize int) error {
	fmt.Println("==================================================")
	fmt.Println("🚀  PIPELINE STEP: INGEST ONRC & FINANCIALS")
	fmt.Println("==================================================")
	fmt.Printf("• Financials Directory: %s\n", cfg.FinancialsDir)
	fmt.Printf("• ONRC File:           %s\n", cfg.ONRCPath)
	fmt.Printf("• Localities File:      %s\n", cfg.LocalitatiPath)
	fmt.Printf("• Dry Run Mode:         %v\n", dryRun)
	fmt.Printf("• Financials Only:      %v\n", financialsOnly)
	if limit > 0 {
		fmt.Printf("• Limit:                %d records\n", limit)
	}
	fmt.Println("--------------------------------------------------")

	// Step 1: Load Geocoder
	fmt.Print("📍 Loading Romanian localities database... ")
	t0 := time.Now()
	geo, err := geocoder.NewLocalitatiGeocoder(cfg.LocalitatiPath)
	if err != nil {
		return fmt.Errorf("load localities: %w", err)
	}
	fmt.Printf("Done in %v\n", time.Since(t0).Round(time.Millisecond))

	// Step 2: Load Financials
	fmt.Print("📊 Ingesting 2025 financial statements (ANAF)... ")
	t0 = time.Now()
	financials, err := parser.LoadFinancials(cfg.FinancialsDir)
	if err != nil {
		return fmt.Errorf("load financials: %w", err)
	}
	fmt.Printf("Loaded %d companies with balance sheets in %v\n", len(financials), time.Since(t0).Round(time.Millisecond))

	// Step 3: Database Loader Setup
	var loader *db.CompanyLoader
	if !dryRun {
		if cfg.DatabaseURL == "" {
			return fmt.Errorf("DATABASE_URL is not configured")
		}
		fmt.Print("🔌 Connecting to Supabase PostgreSQL... ")
		loader, err = db.NewCompanyLoader(ctx, cfg.DatabaseURL, batchSize)
		if err != nil {
			return fmt.Errorf("connect DB: %w", err)
		}
		defer loader.Close()
		fmt.Println("Connected!")
	}

	// Step 4: Stream ONRC records and join
	fmt.Println("⚡ Streaming and joining ONRC records...")
	startTime := time.Now()
	lastReport := time.Now()

	opts := parser.ONRCStreamOptions{
		FilterActiveOnly: !all,
		FinancialsOnly:   financialsOnly,
	}

	var processedCount, geocodedCount, financialCount, pfaCount int64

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
				processedCount, financialCount, pfaCount,
				float64(geocodedCount)/float64(processedCount)*100, rate)
			lastReport = time.Now()
		}

		if limit > 0 && processedCount >= limit {
			return fmt.Errorf("LIMIT_REACHED")
		}
		return nil
	}

	totalRead, matched, err := parser.StreamONRC(cfg.ONRCPath, financials, geo, opts, handler)
	if err != nil && !strings.Contains(err.Error(), "LIMIT_REACHED") {
		return fmt.Errorf("ONRC stream error: %w", err)
	}

	if loader != nil {
		fmt.Print("💾 Flushing remaining records to database... ")
		if err := loader.Flush(ctx); err != nil {
			log.Fatalf("Flush error: %v", err)
		}
		fmt.Println("Done!")
	}

	totalDuration := time.Since(startTime)
	fmt.Println("--------------------------------------------------")
	fmt.Println("✅ Ingestion Pipeline Summary:")
	fmt.Printf("• Total ONRC lines read:   %d\n", totalRead)
	fmt.Printf("• Total companies imported: %d\n", matched)
	fmt.Printf("• With 2025 Financials:    %d\n", financialCount)
	fmt.Printf("• Active PFAs / IIs:       %d\n", pfaCount)
	fmt.Printf("• Successfully Geocoded:   %d (%.1f%%)\n", geocodedCount, float64(geocodedCount)/float64(processedCount)*100)
	if loader != nil {
		fmt.Printf("• Rows saved in Supabase:  %d\n", loader.TotalSaved())
	}
	fmt.Printf("• Total Time:              %v\n", totalDuration.Round(time.Millisecond))
	fmt.Println("==================================================")
	return nil
}

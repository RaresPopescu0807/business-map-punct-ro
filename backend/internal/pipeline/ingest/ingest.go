package ingest

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/config"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/models"
)

// Run executes the raw ONRC and ANAF financial statements ingestion stage.
func Run(ctx context.Context, cfg *config.Config, limit int64, financialsOnly, all, dryRun bool, batchSize int) error {
	fmt.Println("==================================================")
	fmt.Println("🚀  PIPELINE STEP: INGEST ONRC & FINANCIALS")
	fmt.Println("==================================================")
	fmt.Printf("• Financials Directory: %s\n", cfg.FinancialsDir)
	fmt.Printf("• ONRC File:           %s\n", cfg.ONRCPath)
	fmt.Printf("• Dry Run Mode:         %v\n", dryRun)
	fmt.Printf("• Financials Only:      %v\n", financialsOnly)
	if limit > 0 {
		fmt.Printf("• Limit:                %d records\n", limit)
	}
	fmt.Println("--------------------------------------------------")

	// Step 1: Load Financials
	fmt.Print("📊 Ingesting 2025 financial statements (ANAF)... ")
	t0 := time.Now()
	financials, err := LoadFinancials(cfg.FinancialsDir)
	if err != nil {
		return fmt.Errorf("load financials: %w", err)
	}
	fmt.Printf("Loaded %d companies with balance sheets in %v\n", len(financials), time.Since(t0).Round(time.Millisecond))

	// Step 2: Database Loader Setup
	var loader *CompanyLoader
	if !dryRun {
		if cfg.DatabaseURL == "" {
			return fmt.Errorf("DATABASE_URL is not configured")
		}
		fmt.Print("🔌 Connecting to Supabase PostgreSQL... ")
		loader, err = NewCompanyLoader(ctx, cfg.DatabaseURL, batchSize)
		if err != nil {
			return fmt.Errorf("connect DB: %w", err)
		}
		defer loader.Close()
		fmt.Println("Connected!")
	}

	// Step 3: Stream ONRC records and join
	fmt.Println("⚡ Streaming and joining ONRC records...")
	startTime := time.Now()
	lastReport := time.Now()

	opts := ONRCStreamOptions{
		FilterActiveOnly: !all,
		FinancialsOnly:   financialsOnly,
	}

	var processedCount, financialCount, pfaCount int64

	handler := func(comp *models.Company) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		processedCount++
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
			fmt.Printf("   ⏳ Processed: %d | Financials: %d | PFAs: %d (%.0f rec/s)\n",
				processedCount, financialCount, pfaCount, rate)
			lastReport = time.Now()
		}

		if limit > 0 && processedCount >= limit {
			return fmt.Errorf("LIMIT_REACHED")
		}
		return nil
	}

	totalRead, matched, err := StreamONRC(cfg.ONRCPath, financials, opts, handler)
	if err != nil && !strings.Contains(err.Error(), "LIMIT_REACHED") {
		return fmt.Errorf("ONRC stream error: %w", err)
	}

	if loader != nil {
		fmt.Print("💾 Flushing remaining records to database... ")
		if err := loader.Flush(ctx); err != nil {
			log.Fatalf("Flush error: %v", err)
		}
		fmt.Printf("Done! Saved %d records.\n", loader.TotalSaved())
	}

	fmt.Println("==================================================")
	fmt.Println("🎉 INGESTION COMPLETE")
	fmt.Println("==================================================")
	fmt.Printf("• Total ONRC lines read:    %d\n", totalRead)
	fmt.Printf("• Records matched & loaded: %d\n", matched)
	fmt.Printf("• With 2025 Financials:     %d\n", financialCount)
	fmt.Printf("• Total Duration:           %v\n", time.Since(startTime).Round(time.Second))
	fmt.Println("ℹ️  Next step: run 'pipeline -action=geocode' to compute precision coordinates.")
	fmt.Println("==================================================")

	return nil
}

// RunIngest is an alias for Run.
func RunIngest(ctx context.Context, cfg *config.Config, limit int64, financialsOnly, all, dryRun bool, batchSize int) error {
	return Run(ctx, cfg, limit, financialsOnly, all, dryRun, batchSize)
}

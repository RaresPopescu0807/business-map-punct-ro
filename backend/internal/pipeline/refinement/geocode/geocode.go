package geocode

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/refinement/snapshot"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run executes the high-precision multi-tier OSM geocoding refinement pipeline.
func Run(ctx context.Context, pool *pgxpool.Pool, pbfPath string, limit int64, dryRun bool, all bool, batchSize int) error {
	totalStartTime := time.Now()
	fmt.Println("======================================================================")
	fmt.Println("🔬  PIPELINE STEP: HIGH-PRECISION GEOCODER REFINEMENT & MIGRATION")
	fmt.Println("======================================================================")
	if dryRun {
		fmt.Println("ℹ️  Running in DRY-RUN mode (database will not be modified)")
	}
	if limit > 0 {
		fmt.Printf("ℹ️  Limit set to %d companies\n", limit)
	}

	// 1. Load Localities & County Boundaries
	localities, err := geo.LoadLocalitati(geo.ResolvePath("data/localitati.csv"))
	if err != nil {
		return fmt.Errorf("load localitati: %w", err)
	}
	localityGrid := geo.NewLocalityGrid(localities, 0.05)

	countyLookup, err := geo.LoadCountyLookup(geo.ResolvePath("data/county_boundaries.json"))
	if err != nil {
		return fmt.Errorf("load county boundaries: %w", err)
	}
	fmt.Println("✅ Loaded 42 official county polygons from data/county_boundaries.json")

	// 2. Build OSM Spatial Index (2-Pass PBF Stream)
	osmIndex, err := BuildOSMSpatialIndex(pbfPath, localities, localityGrid, countyLookup)
	if err != nil {
		return fmt.Errorf("build osm spatial index: %w", err)
	}

	// 3. Load Auxiliary Data & Target Companies
	maxStreetNumbers, err := LoadMaxStreetNumbers(ctx, pool)
	if err != nil {
		return err
	}

	companies, err := LoadTargetCompanies(ctx, pool, countyLookup, all, limit)
	if err != nil {
		return err
	}

	supplementalAddressMap := LoadAdrComplectare("data/raw_data/09_2026/od_firme.csv")
	resolvedStreetsMap := LoadResolvedStreets("data/strazi_rezolvate.csv")

	// 4. Geocode Target Companies via Hierarchical Strategy Matcher & Fallbacks
	fmt.Println("🚀 Processing geocoding pipeline across ALL unresolved target companies...")
	processingStartTime := time.Now()

	matcher := NewHierarchicalMatcher(maxStreetNumbers, resolvedStreetsMap)
	fallbackResolver := NewFallbackResolver()

	results := make([]GeocodeResult, 0, len(companies))
	var resolvedCount, ruralCount, urbanCount int

	for _, company := range companies {
		isUrban := geo.IsUrbanLocality(company.Loc)
		matchContext := NewMatchContext(company, supplementalAddressMap[company.CUI])

		match, ok := matcher.Match(matchContext, osmIndex)
		if ok {
			results = append(results, GeocodeResult{
				CUI:         int32(company.CUI),
				Lat:         int32(math.Round(match.Point.Lat * 1e6)),
				Lon:         int32(math.Round(match.Point.Lon * 1e6)),
				Status:      match.Status,
				Description: match.Description,
			})
			resolvedCount++
			if isUrban {
				urbanCount++
			} else {
				ruralCount++
			}
		} else {
			fallbackResult, fallbackOk := fallbackResolver.Resolve(company, osmIndex)
			if fallbackOk {
				results = append(results, fallbackResult)
				resolvedCount++
				if isUrban {
					urbanCount++
				} else {
					ruralCount++
				}
			}
		}
	}

	fmt.Printf("✅ Geocoding completed in %v\n", time.Since(processingStartTime).Round(time.Millisecond))
	if len(companies) > 0 {
		fmt.Printf("   • Total resolved companies: %d of %d (%.2f%%)\n", resolvedCount, len(companies), float64(resolvedCount)/float64(len(companies))*100)
	} else {
		fmt.Println("   • No target companies to resolve.")
	}
	fmt.Printf("   • Urban: %d | Rural: %d\n", urbanCount, ruralCount)

	if dryRun {
		fmt.Println("\n======================================================================")
		fmt.Println("🔍  DRY-RUN COMPLETED: No changes were made to the database.")
		fmt.Println("======================================================================")
		return nil
	}

	if len(results) == 0 {
		fmt.Println("\nℹ️  No companies to update. Migration finished.")
		return nil
	}

	// 5. Guard Clamping & Staging File
	var clampedCount int
	results, clampedCount = ClampBoundaryOutliers(results, companies, osmIndex)
	if clampedCount > 0 {
		fmt.Printf("   • Boundary clamped results: %d\n", clampedCount)
	}

	if err := SaveStagingFile("data/geocoding_results_staging.csv", results); err != nil {
		return err
	}

	// 6. Zero-Bloat Supabase Migration
	migrator := NewDatabaseMigrator(pool)
	if err := migrator.Migrate(ctx, results, batchSize, totalStartTime); err != nil {
		return err
	}

	// 7. Refresh compact snapshot cache automatically
	return snapshot.Run(ctx, pool, "data/snapshot_cache.bin.gz")
}

// RunGeocode is an alias for Run.
func RunGeocode(ctx context.Context, pool *pgxpool.Pool, pbfPath string, limit int64, dryRun bool, all bool, batchSize int) error {
	return Run(ctx, pool, pbfPath, limit, dryRun, all, batchSize)
}

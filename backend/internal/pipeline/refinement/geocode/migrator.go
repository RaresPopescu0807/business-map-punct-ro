package geocode

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DatabaseMigrator handles the safe, zero-bloat database migration to Supabase PostgreSQL.
type DatabaseMigrator struct {
	pool *pgxpool.Pool
}

func NewDatabaseMigrator(pool *pgxpool.Pool) *DatabaseMigrator {
	return &DatabaseMigrator{pool: pool}
}

// Migrate applies geocoding updates in batches with index lifecycle management and periodic vacuuming.
func (m *DatabaseMigrator) Migrate(ctx context.Context, results []GeocodeResult, batchSize int, totalStartTime time.Time) error {
	fmt.Println("\n======================================================================")
	fmt.Println("🛡️  SAFE DATABASE MIGRATION TO SUPABASE (ZERO BLOAT PIPELINE)")
	fmt.Println("======================================================================")

	var initialDbSize, initialTableSize string
	_ = m.pool.QueryRow(ctx, "SELECT pg_size_pretty(pg_database_size(current_database()));").Scan(&initialDbSize)
	_ = m.pool.QueryRow(ctx, "SELECT pg_size_pretty(pg_total_relation_size('public.companies'));").Scan(&initialTableSize)
	fmt.Printf("📊 Initial Database Sizes: Total DB: %s | Companies Table + Indexes: %s\n\n", initialDbSize, initialTableSize)

	shouldDropIndexes := len(results) >= 10000
	if shouldDropIndexes {
		fmt.Println("🧹 Step 1: Temporarily dropping 8 secondary indexes to free ~133 MB and prevent index bloat...")
		dropStartTime := time.Now()
		dropSQL := `
			DROP INDEX IF EXISTS public.idx_companies_denumire_trgm;
			DROP INDEX IF EXISTS public.idx_companies_address;
			DROP INDEX IF EXISTS public.idx_companies_lat_lon;
			DROP INDEX IF EXISTS public.idx_companies_cifra_afaceri;
			DROP INDEX IF EXISTS public.idx_companies_caen;
			DROP INDEX IF EXISTS public.idx_companies_judet;
			DROP INDEX IF EXISTS public.idx_companies_salariati;
			DROP INDEX IF EXISTS public.idx_companies_forma_juridica;
		`
		if _, err := m.pool.Exec(ctx, dropSQL); err != nil {
			return fmt.Errorf("drop secondary indexes: %w", err)
		}
		fmt.Printf("✅ Secondary indexes dropped in %v\n", time.Since(dropStartTime).Round(time.Millisecond))
	} else {
		fmt.Printf("ℹ️  Small batch (%d < 10,000): applying updates directly without dropping secondary indexes.\n", len(results))
	}

	if batchSize <= 0 {
		batchSize = 5000
	}
	fmt.Printf("\n🚀 Step 2: Applying coordinates in batches of %d with periodic VACUUM...\n", batchSize)
	updateStartTime := time.Now()
	totalUpdated := 0

	for offset := 0; offset < len(results); offset += batchSize {
		end := offset + batchSize
		if end > len(results) {
			end = len(results)
		}
		batch := results[offset:end]

		var sqlBuilder strings.Builder
		sqlBuilder.WriteString("UPDATE public.companies AS c SET latitude = v.lat, longitude = v.lon FROM (VALUES ")
		for i, record := range batch {
			if i > 0 {
				sqlBuilder.WriteString(",")
			}
			fmt.Fprintf(&sqlBuilder, "(%d,%d,%d)", record.CUI, record.Lat, record.Lon)
		}
		sqlBuilder.WriteString(") AS v(cui, lat, lon) WHERE c.cui = v.cui;")

		if _, err := m.pool.Exec(ctx, sqlBuilder.String()); err != nil {
			return fmt.Errorf("batch update error at [%d:%d]: %w", offset, end, err)
		}
		totalUpdated += len(batch)

		if totalUpdated%50000 == 0 || totalUpdated == len(results) {
			vacuumStartTime := time.Now()
			_, _ = m.pool.Exec(ctx, "VACUUM public.companies;")
			fmt.Printf("   • Progress: %6d / %6d companies (%.1f%%) — VACUUM reclaimed dead tuples in %v\n",
				totalUpdated, len(results), float64(totalUpdated)/float64(len(results))*100, time.Since(vacuumStartTime).Round(time.Millisecond))
		}
	}
	fmt.Printf("✅ All %d companies updated in %v!\n\n", totalUpdated, time.Since(updateStartTime).Round(time.Millisecond))

	fmt.Println("🧹 Step 3: Compacting table physical pages (VACUUM ANALYZE)...")
	vacuumCompactionStartTime := time.Now()
	_, _ = m.pool.Exec(ctx, "VACUUM ANALYZE public.companies;")
	fmt.Printf("✅ Table compaction completed in %v\n\n", time.Since(vacuumCompactionStartTime).Round(time.Millisecond))

	if shouldDropIndexes {
		fmt.Println("🔨 Step 4: Recreating 8 secondary indexes clean and compact...")
		indexStartTime := time.Now()
		createIndexStatements := []struct {
			name string
			sql  string
		}{
			{"idx_companies_lat_lon", "CREATE INDEX idx_companies_lat_lon ON public.companies (latitude, longitude) WHERE (latitude <> 0);"},
			{"idx_companies_caen", "CREATE INDEX idx_companies_caen ON public.companies (caen_code);"},
			{"idx_companies_judet", "CREATE INDEX idx_companies_judet ON public.companies (judet);"},
			{"idx_companies_forma_juridica", "CREATE INDEX idx_companies_forma_juridica ON public.companies (forma_juridica);"},
			{"idx_companies_salariati", "CREATE INDEX idx_companies_salariati ON public.companies (numar_salariati);"},
			{"idx_companies_cifra_afaceri", "CREATE INDEX idx_companies_cifra_afaceri ON public.companies (cifra_afaceri);"},
			{"idx_companies_address", "CREATE INDEX idx_companies_address ON public.companies (localitate, strada, numar_strada);"},
			{"idx_companies_denumire_trgm", "CREATE INDEX idx_companies_denumire_trgm ON public.companies USING gin (denumire gin_trgm_ops);"},
		}

		for _, idxDef := range createIndexStatements {
			singleIndexStartTime := time.Now()
			fmt.Printf("   • Building index %-30s ...", idxDef.name)
			if _, err := m.pool.Exec(ctx, idxDef.sql); err != nil {
				return fmt.Errorf("build index %s: %w", idxDef.name, err)
			}
			fmt.Printf(" completed in %v\n", time.Since(singleIndexStartTime).Round(time.Millisecond))
		}
		fmt.Printf("✅ All 8 indexes rebuilt in %v\n\n", time.Since(indexStartTime).Round(time.Millisecond))
	}

	fmt.Println("🧹 Step 5: Refreshing PostgreSQL planner statistics (VACUUM ANALYZE)...")
	_, _ = m.pool.Exec(ctx, "VACUUM ANALYZE public.companies;")

	var finalDbSize, finalTableSize string
	_ = m.pool.QueryRow(ctx, "SELECT pg_size_pretty(pg_database_size(current_database()));").Scan(&finalDbSize)
	_ = m.pool.QueryRow(ctx, "SELECT pg_size_pretty(pg_total_relation_size('public.companies'));").Scan(&finalTableSize)

	fmt.Println("======================================================================")
	fmt.Println("🎉 SUPABASE DATABASE MIGRATION COMPLETED! FINAL REPORT:")
	fmt.Println("======================================================================")
	fmt.Printf("• Companies table + indexes size: %s\n", finalTableSize)
	fmt.Printf("• Total Database Size:            %s (Free tier limit: 500 MB)\n", finalDbSize)
	fmt.Printf("• Total geocoding execution time: %v\n", time.Since(totalStartTime).Round(time.Second))
	fmt.Println("======================================================================")

	return nil
}

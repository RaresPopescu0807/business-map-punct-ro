package snapshot

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/klauspost/compress/gzip"
)

// Run queries all valid company coordinates from Supabase and rebuilds the compact binary cache.
func Run(ctx context.Context, pool *pgxpool.Pool, cachePath string) error {
	t0 := time.Now()
	cachePath = geo.ResolvePath(cachePath)

	fmt.Println("======================================================================")
	fmt.Println("📦  PIPELINE STEP: REBUILD COMPACT BINARY SNAPSHOT CACHE")
	fmt.Println("======================================================================")
	fmt.Printf("• Target cache: %s\n\n", cachePath)

	fmt.Println("📥 Querying all valid company coordinates from Supabase...")
	query := `
		SELECT 
			cui, 
			ROUND((longitude::numeric / 1000000.0), 6)::float8, 
			ROUND((latitude::numeric / 1000000.0), 6)::float8, 
			COALESCE(caen_code, ''), 
			forma_juridica, 
			cifra_afaceri, 
			numar_salariati
		FROM public.companies
		WHERE latitude != 0 AND longitude != 0;
	`

	rows, err := pool.Query(ctx, query)
	if err != nil {
		return fmt.Errorf("query coordinates: %w", err)
	}
	defer rows.Close()

	type CompactPoint = []any
	points := make([]CompactPoint, 0, 1000000)

	for rows.Next() {
		var cui int64
		var lon, lat float64
		var caen, formaJuridica string
		var cifraAfaceri int64
		var salariati int32

		if err := rows.Scan(&cui, &lon, &lat, &caen, &formaJuridica, &cifraAfaceri, &salariati); err != nil {
			continue
		}

		points = append(points, []any{
			cui, lon, lat, caen, formaJuridica, cifraAfaceri, salariati,
		})
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("rows iterate: %w", err)
	}

	fmt.Printf("✅ Fetched %d points in %v. Serializing & compressing...\n", len(points), time.Since(t0).Round(time.Millisecond))

	rawJSON, err := json.Marshal(points)
	if err != nil {
		return fmt.Errorf("marshal JSON: %w", err)
	}

	var buf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return fmt.Errorf("gzip writer: %w", err)
	}
	if _, err := gw.Write(rawJSON); err != nil {
		return fmt.Errorf("gzip write: %w", err)
	}
	if err := gw.Close(); err != nil {
		return fmt.Errorf("gzip close: %w", err)
	}

	compressedBytes := buf.Bytes()
	hash := md5.Sum(compressedBytes)
	etag := fmt.Sprintf("\"%s\"", hex.EncodeToString(hash[:]))

	if err := os.WriteFile(cachePath, compressedBytes, 0644); err != nil {
		return fmt.Errorf("write cache file: %w", err)
	}

	metaPath := strings.TrimSuffix(cachePath, ".bin.gz") + ".meta.json"
	metaJSON, _ := json.Marshal(map[string]any{
		"total_points": len(points),
		"etag":         etag,
		"created_at":   time.Now(),
	})
	_ = os.WriteFile(metaPath, metaJSON, 0644)

	fmt.Printf("🎉 Successfully saved binary cache to %s (%.2f MB, ETag: %s) in %v!\n\n",
		cachePath, float64(len(compressedBytes))/(1024*1024), etag, time.Since(t0).Round(time.Millisecond))

	return nil
}

// RunSnapshot is an alias for Run.
func RunSnapshot(ctx context.Context, pool *pgxpool.Pool, cachePath string) error {
	return Run(ctx, pool, cachePath)
}

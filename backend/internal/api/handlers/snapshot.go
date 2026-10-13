package handlers

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/klauspost/compress/gzip"
)

func getSnapshotCachePath() string {
	if p := os.Getenv("SNAPSHOT_CACHE_PATH"); p != "" {
		return p
	}
	candidates := []string{
		"data/snapshot_cache.bin.gz",
		"../data/snapshot_cache.bin.gz",
		"../../data/snapshot_cache.bin.gz",
		"../../../data/snapshot_cache.bin.gz",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return "data/snapshot_cache.bin.gz"
}

type SnapshotManager struct {
	pool        *pgxpool.Pool
	mu          sync.RWMutex
	cachedGzip  []byte
	etag        string
	totalPoints int
	lastUpdated time.Time
	isBuilding  bool
}

func NewSnapshotManager(pool *pgxpool.Pool) *SnapshotManager {
	mgr := &SnapshotManager{
		pool: pool,
	}
	mgr.LoadFromDiskCache()
	return mgr
}

func (s *SnapshotManager) LoadFromDiskCache() bool {
	cachePath := getSnapshotCachePath()
	data, err := os.ReadFile(cachePath)
	if err != nil || len(data) == 0 {
		return false
	}

	hash := md5.Sum(data)
	etag := fmt.Sprintf("\"%s\"", hex.EncodeToString(hash[:]))

	totalPts := 0
	metaPath := strings.TrimSuffix(cachePath, ".bin.gz") + ".meta.json"
	if metaBytes, err := os.ReadFile(metaPath); err == nil {
		var meta struct {
			TotalPoints int `json:"total_points"`
		}
		if err := json.Unmarshal(metaBytes, &meta); err == nil {
			totalPts = meta.TotalPoints
		}
	}

	s.mu.Lock()
	s.cachedGzip = data
	s.etag = etag
	s.totalPoints = totalPts
	s.lastUpdated = time.Now()
	s.mu.Unlock()

	log.Printf("⚡ Loaded snapshot instantly from disk cache (%s, %.1f MB, %d points)\n",
		cachePath, float64(len(data))/(1024*1024), totalPts)
	return true
}

// BuildSnapshot fetches all coordinates from Supabase and prepares the cached gzipped buffer
func (s *SnapshotManager) BuildSnapshot(ctx context.Context) error {
	s.mu.Lock()
	if s.isBuilding {
		s.mu.Unlock()
		return nil
	}
	s.isBuilding = true
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.isBuilding = false
		s.mu.Unlock()
	}()

	log.Println("🔄 Building in-memory coordinate snapshot from Supabase...")
	t0 := time.Now()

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
		WHERE latitude != 0 AND longitude != 0
	`

	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return fmt.Errorf("query companies: %w", err)
	}
	defer rows.Close()

	// Compact record: [cui, lon, lat, caen, legalForm, turnover, employees]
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
			cui,
			lon,
			lat,
			caen,
			formaJuridica,
			cifraAfaceri,
			salariati,
		})
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("rows iteration: %w", err)
	}

	rawJSON, err := json.Marshal(points)
	if err != nil {
		return fmt.Errorf("marshal json: %w", err)
	}

	// Compress with klauspost/compress/gzip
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

	// Compute ETag
	hash := md5.Sum(compressedBytes)
	etag := fmt.Sprintf("\"%s\"", hex.EncodeToString(hash[:]))

	s.mu.Lock()
	s.cachedGzip = compressedBytes
	s.etag = etag
	s.totalPoints = len(points)
	s.lastUpdated = time.Now()
	s.mu.Unlock()

	cachePath := getSnapshotCachePath()
	_ = os.WriteFile(cachePath, compressedBytes, 0644)
	metaPath := strings.TrimSuffix(cachePath, ".bin.gz") + ".meta.json"
	metaBytes, _ := json.Marshal(map[string]int{"total_points": len(points)})
	_ = os.WriteFile(metaPath, metaBytes, 0644)

	log.Printf("✅ Snapshot ready: %d points, %d raw bytes -> %d compressed bytes (%.1f MB) in %v\n",
		len(points),
		len(rawJSON),
		len(compressedBytes),
		float64(len(compressedBytes))/(1024*1024),
		time.Since(t0).Round(time.Millisecond),
	)

	return nil
}

// ServeSnapshotHandler handles GET /api/v1/snapshot
func (s *SnapshotManager) ServeSnapshotHandler(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	cached := s.cachedGzip
	etag := s.etag
	count := s.totalPoints
	s.mu.RUnlock()

	if len(cached) == 0 {
		// If cache isn't ready, trigger a build synchronously
		if err := s.BuildSnapshot(r.Context()); err != nil {
			http.Error(w, fmt.Sprintf("failed to build snapshot: %v", err), http.StatusInternalServerError)
			return
		}
		s.mu.RLock()
		cached = s.cachedGzip
		etag = s.etag
		count = s.totalPoints
		s.mu.RUnlock()
	}

	// Check client ETag cache
	if match := r.Header.Get("If-None-Match"); match != "" && match == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Total-Count", fmt.Sprintf("%d", count))
	w.WriteHeader(http.StatusOK)

	_, _ = w.Write(cached)
}

// SnapshotsInfoHandler handles GET /api/v1/snapshots
func (s *SnapshotManager) SnapshotsInfoHandler(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	info := map[string]any{
		"available_snapshots": []map[string]any{
			{
				"id":           "2025",
				"label":        "Anul Financiar 2024 (Depunere 2025)",
				"total_points": s.totalPoints,
				"last_updated": s.lastUpdated.Format(time.RFC3339),
			},
		},
		"current_snapshot": "2025",
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(info)
}

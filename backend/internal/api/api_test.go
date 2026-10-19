package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/config"
)

func setupTestRouter(t *testing.T) (http.Handler, *pgxpool.Pool) {
	cfg := config.LoadConfig()
	if cfg.DatabaseURL == "" {
		t.Skip("DATABASE_URL not set, skipping live API tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}

	router := NewRouter(context.Background(), pool)
	return router, pool
}

func TestLiveAPIEndpoints(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer pool.Close()

	server := httptest.NewServer(router)
	defer server.Close()

	client := server.Client()

	// 1. Health check
	t.Run("HealthCheck", func(t *testing.T) {
		resp, err := client.Get(server.URL + "/health")
		if err != nil {
			t.Fatalf("GET /health failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected 200 OK, got %d", resp.StatusCode)
		}
	})

	// 2. Snapshots list
	t.Run("SnapshotsList", func(t *testing.T) {
		resp, err := client.Get(server.URL + "/api/v1/snapshots")
		if err != nil {
			t.Fatalf("GET /api/v1/snapshots failed: %v", err)
		}
		defer resp.Body.Close()

		var res struct {
			AvailableSnapshots []struct {
				ID          string `json:"id"`
				TotalPoints int    `json:"total_points"`
			} `json:"available_snapshots"`
			CurrentSnapshot string `json:"current_snapshot"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
			t.Fatalf("Failed to decode snapshots JSON: %v", err)
		}

		if len(res.AvailableSnapshots) == 0 {
			t.Fatalf("Expected at least 1 available snapshot, got 0")
		}
		if res.AvailableSnapshots[0].TotalPoints < 800000 {
			t.Errorf("Expected >800,000 points in snapshot, got %d", res.AvailableSnapshots[0].TotalPoints)
		}
		t.Logf("Verified snapshot: id=%s, points=%d", res.CurrentSnapshot, res.AvailableSnapshots[0].TotalPoints)
	})

	// 3. Snapshot download & stream
	t.Run("SnapshotDownload", func(t *testing.T) {
		resp, err := client.Get(server.URL + "/api/v1/snapshot")
		if err != nil {
			t.Fatalf("GET /api/v1/snapshot failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("Expected 200 OK, got %d", resp.StatusCode)
		}

		// http.Client transparently decompresses responses with Content-Encoding: gzip
		var points [][]any
		if err := json.NewDecoder(resp.Body).Decode(&points); err != nil {
			t.Fatalf("Failed to decode streamed snapshot JSON: %v", err)
		}

		if len(points) < 800000 {
			t.Errorf("Streamed snapshot has fewer than 800,000 points: %d", len(points))
		}
		t.Logf("Streamed snapshot successfully parsed: %d company coordinates", len(points))
	})

	// 4. Filter by county
	t.Run("FilterCounty", func(t *testing.T) {
		resp, err := client.Get(server.URL + "/api/v1/filter?judet=CJ&limit=10")
		if err != nil {
			t.Fatalf("GET /api/v1/filter failed: %v", err)
		}
		defer resp.Body.Close()

		var cuis []int64
		if err := json.NewDecoder(resp.Body).Decode(&cuis); err != nil {
			t.Fatalf("Failed to decode filter CUIs: %v", err)
		}

		if len(cuis) == 0 {
			t.Errorf("Filter for judet=CJ returned 0 CUIs")
		}
		t.Logf("Filter judet=CJ returned %d matching company CUIs", len(cuis))
	})
}

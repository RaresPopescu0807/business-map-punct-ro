package api

import (
	"context"
	"encoding/json"
	"fmt"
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

	// 4. Search company by name
	var sampleCUI int64
	var sampleLat, sampleLon float64
	t.Run("SearchCompany", func(t *testing.T) {
		resp, err := client.Get(server.URL + "/api/v1/search?q=DEDEMAN&limit=3")
		if err != nil {
			t.Fatalf("GET /api/v1/search failed: %v", err)
		}
		defer resp.Body.Close()

		var results []struct {
			CUI       int64   `json:"cui"`
			Denumire  string  `json:"denumire"`
			Judet     string  `json:"judet"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
			t.Fatalf("Failed to decode search results: %v", err)
		}

		if len(results) == 0 {
			t.Fatalf("Search for 'DEDEMAN' returned 0 results")
		}
		sampleCUI = results[0].CUI
		sampleLat = results[0].Latitude
		sampleLon = results[0].Longitude
		t.Logf("Found company: CUI=%d, Denumire=%s, Loc=(%.6f, %.6f)", sampleCUI, results[0].Denumire, sampleLat, sampleLon)
	})

	// 5. Get company details
	t.Run("GetCompanyDetails", func(t *testing.T) {
		if sampleCUI == 0 {
			t.Skip("No sample CUI from search test")
		}
		url := fmt.Sprintf("%s/api/v1/company?cui=%d", server.URL, sampleCUI)
		resp, err := client.Get(url)
		if err != nil {
			t.Fatalf("GET /api/v1/company failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("Expected 200 OK, got %d", resp.StatusCode)
		}

		var detail struct {
			CUI            int64  `json:"cui"`
			Denumire       string `json:"denumire"`
			AdresaCompleta string `json:"adresa_completa"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
			t.Fatalf("Failed to decode company details: %v", err)
		}
		if detail.CUI != sampleCUI {
			t.Errorf("Expected CUI %d, got %d", sampleCUI, detail.CUI)
		}
		t.Logf("Company detail verified: CUI=%d, Name=%s, Address=%s", detail.CUI, detail.Denumire, detail.AdresaCompleta)
	})

	// 6. Filter by county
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

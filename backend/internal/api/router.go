package api

import (
	"context"
	"net/http"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/api/handlers"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewRouter(ctx context.Context, pool *pgxpool.Pool) http.Handler {
	r := chi.NewRouter()

	// Standard middlewares
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(60 * time.Second))

	// CORS configuration for local dev and production
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"http://localhost:*", "http://127.0.0.1:*", "*"},
		AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "If-None-Match"},
		ExposedHeaders:   []string{"Link", "ETag", "X-Total-Count", "X-Result-Count", "Content-Disposition"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	snapshotMgr := handlers.NewSnapshotManager(pool)
	// Asynchronously pre-warm the snapshot cache in background
	go func() {
		_ = snapshotMgr.BuildSnapshot(context.Background())
	}()

	filterHandler := handlers.NewFilterHandler(pool)
	exportHandler := handlers.NewExportHandler(pool)
	pointHandler := handlers.NewPointHandler(pool)
	companyHandler := handlers.NewCompanyHandler(pool)
	searchHandler := handlers.NewSearchHandler(pool)

	r.Get("/health", handlers.HealthCheckHandler)

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", handlers.HealthCheckHandler)
		r.Get("/snapshots", snapshotMgr.SnapshotsInfoHandler)
		r.Get("/snapshot", snapshotMgr.ServeSnapshotHandler)
		r.Get("/filter", filterHandler.ServeHTTP)
		r.Get("/export", exportHandler.ServeHTTP)
		r.Get("/point", pointHandler.ServeHTTP)
		r.Get("/company", companyHandler.ServeHTTP)
		r.Get("/search", searchHandler.ServeHTTP)
	})

	return r
}

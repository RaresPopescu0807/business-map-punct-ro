package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/api"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/config"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg := config.LoadConfig()

	fmt.Println("==================================================")
	fmt.Println("🚀 Romanian Business Map - API Server")
	fmt.Println("==================================================")
	fmt.Printf("• Port:        %s\n", cfg.Port)
	fmt.Printf("• Environment: %s\n", cfg.Environment)
	fmt.Println("--------------------------------------------------")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Initialize Supabase PostgreSQL pool
	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("❌ Failed to parse DATABASE_URL: %v", err)
	}

	// Disable statement cache for Supavisor transaction pooler compatibility
	poolConfig.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	poolConfig.MaxConns = 15
	poolConfig.MinConns = 2
	poolConfig.MaxConnLifetime = 1 * time.Hour

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		log.Fatalf("❌ Failed to connect to database: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Printf("⚠️ Database ping warning: %v (serving snapshot from disk cache)\n", err)
	} else {
		fmt.Println("✅ Supabase PostgreSQL connected successfully")
	}

	router := api.NewRouter(ctx, pool)

	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		fmt.Printf("📡 HTTP Server listening on http://localhost:%s\n", cfg.Port)
		fmt.Println("==================================================")
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if err != nil && err != http.ErrServerClosed {
			log.Fatalf("❌ Server error: %v", err)
		}
	case <-ctx.Done():
		fmt.Println("\n🛑 Shutting down gracefully...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("Server shutdown error: %v", err)
		}
		fmt.Println("👋 Server stopped")
	}
}

package main

import (
	"context"
	"log"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DBPoolProvider lazily initializes and manages the lifecycle of a pgxpool.Pool for pipeline actions.
type DBPoolProvider struct {
	ctx   context.Context
	dbURL string
	pool  *pgxpool.Pool
}

// NewDBPoolProvider creates a new DBPoolProvider instance.
func NewDBPoolProvider(ctx context.Context, dbURL string) *DBPoolProvider {
	return &DBPoolProvider{
		ctx:   ctx,
		dbURL: dbURL,
	}
}

// Pool returns the initialized database connection pool, lazily connecting on first call.
func (p *DBPoolProvider) Pool() *pgxpool.Pool {
	if p.pool == nil {
		if p.dbURL == "" {
			log.Fatal("❌ DATABASE_URL is not configured in .env")
		}
		pool, err := db.NewPool(p.ctx, p.dbURL)
		if err != nil {
			log.Fatalf("❌ Connect to DB: %v", err)
		}
		p.pool = pool
	}
	return p.pool
}

// Get is an alias for Pool.
func (p *DBPoolProvider) Get() *pgxpool.Pool {
	return p.Pool()
}

// Close gracefully closes the connection pool if it was established.
func (p *DBPoolProvider) Close() {
	if p.pool != nil {
		p.pool.Close()
	}
}

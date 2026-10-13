package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PoolOptions holds configuration options for a database connection pool.
type PoolOptions struct {
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
}

// DefaultPoolOptions returns recommended settings for Supabase PostgreSQL with Supavisor transaction pooler.
func DefaultPoolOptions() PoolOptions {
	return PoolOptions{
		MaxConns:        15,
		MinConns:        2,
		MaxConnLifetime: 1 * time.Hour,
	}
}

// NewPoolConfig constructs a pgxpool.Config with Supavisor compatibility and pool settings.
func NewPoolConfig(dbURL string, opts PoolOptions) (*pgxpool.Config, error) {
	if dbURL == "" {
		return nil, fmt.Errorf("database URL is required")
	}

	config, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		return nil, fmt.Errorf("parse db url: %w", err)
	}

	// Disable statement caching for Supavisor transaction pooler compatibility
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	if opts.MaxConns > 0 {
		config.MaxConns = opts.MaxConns
	}
	if opts.MinConns > 0 {
		config.MinConns = opts.MinConns
	}
	if opts.MaxConnLifetime > 0 {
		config.MaxConnLifetime = opts.MaxConnLifetime
	}

	return config, nil
}

// NewPool creates a verified pgxpool.Pool using DefaultPoolOptions.
func NewPool(ctx context.Context, dbURL string) (*pgxpool.Pool, error) {
	return NewPoolWithOptions(ctx, dbURL, DefaultPoolOptions())
}

// NewPoolWithOptions creates a verified pgxpool.Pool using custom PoolOptions.
func NewPoolWithOptions(ctx context.Context, dbURL string, opts PoolOptions) (*pgxpool.Pool, error) {
	config, err := NewPoolConfig(dbURL, opts)
	if err != nil {
		return nil, err
	}

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("connect to db: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping db: %w", err)
	}

	return pool, nil
}

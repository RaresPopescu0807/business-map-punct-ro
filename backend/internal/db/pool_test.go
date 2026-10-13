package db

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestDefaultPoolOptions(t *testing.T) {
	opts := DefaultPoolOptions()
	if opts.MaxConns != 15 {
		t.Errorf("expected MaxConns=15, got %d", opts.MaxConns)
	}
	if opts.MinConns != 2 {
		t.Errorf("expected MinConns=2, got %d", opts.MinConns)
	}
	if opts.MaxConnLifetime != 1*time.Hour {
		t.Errorf("expected MaxConnLifetime=1h, got %v", opts.MaxConnLifetime)
	}
}

func TestNewPoolConfig(t *testing.T) {
	t.Run("empty URL returns error", func(t *testing.T) {
		_, err := NewPoolConfig("", DefaultPoolOptions())
		if err == nil {
			t.Fatal("expected error for empty db URL, got nil")
		}
	})

	t.Run("invalid URL returns error", func(t *testing.T) {
		_, err := NewPoolConfig("postgres://invalid URL with spaces", DefaultPoolOptions())
		if err == nil {
			t.Fatal("expected error for invalid db URL, got nil")
		}
	})

	t.Run("valid URL sets options correctly", func(t *testing.T) {
		url := "postgres://user:pass@localhost:5432/testdb"
		opts := PoolOptions{
			MaxConns:        20,
			MinConns:        5,
			MaxConnLifetime: 30 * time.Minute,
		}
		cfg, err := NewPoolConfig(url, opts)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.ConnConfig.DefaultQueryExecMode != pgx.QueryExecModeSimpleProtocol {
			t.Errorf("expected QueryExecModeSimpleProtocol, got %v", cfg.ConnConfig.DefaultQueryExecMode)
		}
		if cfg.MaxConns != 20 {
			t.Errorf("expected MaxConns=20, got %d", cfg.MaxConns)
		}
		if cfg.MinConns != 5 {
			t.Errorf("expected MinConns=5, got %d", cfg.MinConns)
		}
		if cfg.MaxConnLifetime != 30*time.Minute {
			t.Errorf("expected MaxConnLifetime=30m, got %v", cfg.MaxConnLifetime)
		}
	})
}

func TestNewPoolEmptyURL(t *testing.T) {
	ctx := context.Background()
	_, err := NewPool(ctx, "")
	if err == nil {
		t.Fatal("expected error when db URL is empty, got nil")
	}
}

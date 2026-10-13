package main

import (
	"context"
	"testing"
)

func TestDBPoolProviderLifecycle(t *testing.T) {
	ctx := context.Background()

	t.Run("closes cleanly when uninitialized", func(t *testing.T) {
		provider := NewDBPoolProvider(ctx, "")
		// Should not panic when closing uninitialized pool
		provider.Close()
	})

	t.Run("creates provider instance correctly", func(t *testing.T) {
		provider := NewDBPoolProvider(ctx, "postgres://user:pass@localhost:5432/db")
		if provider == nil {
			t.Fatal("expected non-nil provider")
		}
		if provider.dbURL != "postgres://user:pass@localhost:5432/db" {
			t.Errorf("expected URL to match, got %s", provider.dbURL)
		}
	})
}

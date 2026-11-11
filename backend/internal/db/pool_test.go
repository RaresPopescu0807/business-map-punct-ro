package db

import (
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestConnConfig(t *testing.T) {
	for _, databaseURL := range []string{"", "postgres://invalid URL with spaces"} {
		if _, err := pgxConnConfig(databaseURL); err == nil {
			t.Errorf("pgxConnConfig(%q): no error", databaseURL)
		}
	}
	pgxConfig, err := pgxConnConfig("postgres://user:pass@localhost:5432/testdb")
	if err != nil {
		t.Fatal(err)
	}
	if pgxConfig.DefaultQueryExecMode != pgx.QueryExecModeSimpleProtocol {
		t.Errorf("query exec mode %v, want simple protocol", pgxConfig.DefaultQueryExecMode)
	}
}

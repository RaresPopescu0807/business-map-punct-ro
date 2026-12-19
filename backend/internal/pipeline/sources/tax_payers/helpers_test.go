package tax_payers

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/db"
)

// fixtureRow returns testdata/answer.json's company as the pipeline reads it from
// anaf.taxpayers (TestReadAShard checks it against the migration), with changes.
func fixtureRow(changes ...func(*taxpayerRow)) taxpayerRow {
	row := taxpayerRow{
		CUI: 14399840, Found: true, CheckedOn: "2026-11-12",
		Address:           "MUNICIPIUL BUCUREŞTI, SECTOR 2, STR. GARA HERĂSTRĂU, NR.6, CLADIREA GLOBALWORTH SQUARE, ET.1,2,3,5,8",
		RegistrationState: "INREGISTRAT din data 29.08.2006",
		CAEN:              "4754",
		Ownership:         "PROPR.PRIVATA-CAPITAL PRIVAT AUTOHTON SI STRAIN",
		VAT:               true,
		SeatCounty:        "MUNICIPIUL BUCUREŞTI", SeatLocality: "Sector 6 Mun. Bucureşti", SeatStreet: "Şos. Virtuţii",
		SeatNumber: "148", SeatPostcode: "60787",
		DomicileCounty: "MUNICIPIUL BUCUREŞTI", DomicileLocality: "Sector 2 Mun. Bucureşti", DomicileStreet: "Str. Gara Herăstrău",
		DomicileNumber: "6",
	}
	for _, change := range changes {
		change(&row)
	}
	return row
}

// testShard returns a transaction on ANAF_TEST_DATABASE_URL, a local database migrated with
// consumer/migrations, rolled back when the test ends; it skips the test without one.
func testShard(t *testing.T) *sqlx.Tx {
	t.Helper()
	databaseURL := os.Getenv("ANAF_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("no ANAF_TEST_DATABASE_URL")
	}
	if parsed, err := url.Parse(databaseURL); err != nil || parsed.Hostname() != "localhost" && parsed.Hostname() != "127.0.0.1" {
		t.Fatal("ANAF_TEST_DATABASE_URL must be a local database")
	}
	database, err := db.Open(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	tx, err := database.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	return tx
}

// saveAnswer keeps an answer about cuis with anaf.save_answer.
func saveAnswer(t *testing.T, shard *sqlx.Tx, cuis []int64, answer []byte) {
	t.Helper()
	var saved bool
	if err := shard.QueryRow("select anaf.save_answer($1, $2::jsonb)", cuis, string(answer)).Scan(&saved); err != nil || !saved {
		t.Fatalf("save_answer: %v, %v", saved, err)
	}
}

// sampleDir returns data/raw_data/anaf_sample (git-ignored), or skips the test.
func sampleDir(t *testing.T) string {
	t.Helper()
	directory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		candidate := filepath.Join(directory, "data", "raw_data", "anaf_sample")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		if parent := filepath.Dir(directory); parent != directory {
			directory = parent
		} else {
			t.Skip("no data/raw_data/anaf_sample")
		}
	}
}

package tax_payers

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

func TestRequestedCUIs(t *testing.T) {
	companies := []repository.Company{{CUI: 30}, {CUI: 10}, {CUI: 20}}
	if cuis := requestedCUIs(companies, 0); !slices.Equal(cuis, []int64{10, 20, 30}) {
		t.Errorf("all: %v", cuis)
	}
	if cuis := requestedCUIs(companies, 2); !slices.Equal(cuis, []int64{10, 20}) {
		t.Errorf("limit 2: %v", cuis)
	}
}

func TestShardCUIs(t *testing.T) {
	shards := shardCUIs([]int64{3, 4, 5, 6, 7, 14399840}, 3)
	if want := [][]int64{{3, 6}, {4, 7}, {5, 14399840}}; !reflect.DeepEqual(shards, want) {
		t.Errorf("shards %v, want %v", shards, want)
	}
}

func TestAskRuns(t *testing.T) {
	for waiting, want := range map[int64]string{
		0:      "nothing to ask",
		1:      "about 1s of asking: 1 run(s), one every 15 minutes, or make anaf-ask SHARD=2 to start one now",
		430000: "about 1h18m50s of asking: 7 run(s), one every 15 minutes, or make anaf-ask SHARD=2 to start one now",
	} {
		if got := askRuns(2, waiting); got != want {
			t.Errorf("askRuns(2, %d) = %q, want %q", waiting, got, want)
		}
	}
}

// TestReadAShard keeps testdata/answer.json with the migration's anaf.save_answer and reads it
// back; it needs ANAF_TEST_DATABASE_URL.
func TestReadAShard(t *testing.T) {
	shard := testShard(t)
	answer, err := os.ReadFile("testdata/answer.json")
	if err != nil {
		t.Fatal(err)
	}
	saveAnswer(t, shard, []int64{14399840, 999999991}, answer)

	// Every field of the answer is a column, typed, and null only where ANAF sent "".
	var fields, nonEmptyFields int
	var fixture struct{ Found []map[string]map[string]any }
	if err := json.Unmarshal(answer, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, section := range fixture.Found[0] {
		for name, value := range section {
			if name != "perioade_TVA" {
				fields++
				if value != "" {
					nonEmptyFields++
				}
			}
		}
	}
	var columns, nonNullColumns int
	err = shard.QueryRow(`
		select (select count(*) from information_schema.columns where table_schema = 'anaf' and table_name = 'taxpayers'),
		  (select count(*) from jsonb_each(to_jsonb(taxpayers)) where value <> 'null')
		from anaf.taxpayers where cui = 14399840`).Scan(&columns, &nonNullColumns)
	if err != nil {
		t.Fatal(err)
	}
	// Besides ANAF's fields: asked_at and found.
	if columns != fields+2 || nonNullColumns != nonEmptyFields+2 {
		t.Errorf("%d columns, %d not null; want %d, %d", columns, nonNullColumns, fields+2, nonEmptyFields+2)
	}

	records := map[int32]record{}
	if err := readRecords(t.Context(), shard, records); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(records[14399840], fixtureRecord) {
		t.Errorf("record %+v\nwant   %+v", records[14399840], fixtureRecord)
	}
	today := time.Now().In(bucharest(t)).Format(time.DateOnly)
	if notFound, ok := records[999999991]; !ok || !reflect.DeepEqual(notFound, record{checkedOn: today}) {
		t.Errorf("not found: %+v, %v", notFound, ok)
	}

	// Without ANAF's date, the day it was asked in Bucharest: 23:30 UTC is already the next day.
	if _, err := shard.Exec("update anaf.taxpayers set data = null, asked_at = '2026-11-12 23:30Z' where cui = 14399840"); err != nil {
		t.Fatal(err)
	}
	if err := readRecords(t.Context(), shard, records); err != nil {
		t.Fatal(err)
	}
	if checkedOn := records[14399840].checkedOn; checkedOn != "2026-11-13" {
		t.Errorf("found without a date: checked on %s", checkedOn)
	}

	// A newer answer replaces the company's row and its VAT periods.
	saveAnswer(t, shard, []int64{14399840, 999999991}, answer)
	var rows, periods int
	if err := shard.QueryRow(`select (select count(*) from anaf.taxpayers where cui in (14399840, 999999991)),
		  (select count(*) from anaf.vat_periods where cui = 14399840)`).Scan(&rows, &periods); err != nil {
		t.Fatal(err)
	}
	if rows != 2 || periods != 1 {
		t.Errorf("%d rows and %d VAT periods after a newer answer, want 2 and 1", rows, periods)
	}
}

func bucharest(t *testing.T) *time.Location {
	location, err := time.LoadLocation("Europe/Bucharest")
	if err != nil {
		t.Fatal(err)
	}
	return location
}

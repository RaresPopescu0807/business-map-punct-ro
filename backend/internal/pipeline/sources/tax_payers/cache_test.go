package tax_payers

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestCacheKeepsTheNewestAnswer(t *testing.T) {
	answerCache := cache{directory: filepath.Join(t.TempDir(), "anaf")} // created by the first write
	firstAsked := time.Date(2026, 11, 9, 23, 30, 0, 0, time.UTC)        // already the 10th in Bucharest
	secondAsked := time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC)

	// On the 10th 1 and 2 are found and 3 is not; on the 11th 2 is no longer known.
	firstBody := answerBody(t, []int32{1, 2}, []int32{3}, func(taxpayer map[string]any) {
		setField(taxpayer, "date_generale.data", "2026-11-10")
		setField(taxpayer, "date_generale.cod_CAEN", "6201")
	})
	if err := answerCache.write(firstAsked, []int32{1, 2, 3}, firstBody); err != nil {
		t.Fatal(err)
	}
	if err := answerCache.write(secondAsked, []int32{2}, answerBody(t, nil, []int32{2}, nil)); err != nil {
		t.Fatal(err)
	}
	// What an interrupted write may leave, and anything else, is not read.
	if err := os.WriteFile(filepath.Join(answerCache.directory, "2026-11-12T090000-4-1.json.gz.123456"), []byte("half"), 0o644); err != nil {
		t.Fatal(err)
	}

	fileNames, _ := filepath.Glob(filepath.Join(answerCache.directory, "*.json.gz"))
	for i := range fileNames {
		fileNames[i] = filepath.Base(fileNames[i])
	}
	if want := []string{"2026-11-10T013000-1-3.json.gz", "2026-11-11T120000-2-1.json.gz"}; !slices.Equal(fileNames, want) {
		t.Errorf("cache files %v, want %v", fileNames, want)
	}

	records, err := answerCache.load()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 3 {
		t.Fatalf("%d records, want 3", len(records))
	}
	if got := records[1]; !got.found() || got.checkedOn != "2026-11-10" || got.caen != "6201" {
		t.Errorf("found on the 10th: %+v", got)
	}
	if got := records[2]; got.found() || got.checkedOn != "2026-11-11" {
		t.Errorf("not found on the 11th, after being found on the 10th: %+v", got)
	}
	if got := records[3]; got.found() || got.checkedOn != "2026-11-10" {
		t.Errorf("not found on the 10th, dated by the file: %+v", got)
	}
}

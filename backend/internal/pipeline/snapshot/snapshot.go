// Package snapshot is the last step of the pipeline: for each year the map shows, it builds
// what the map loads in a single request, every location with placed companies, how many
// there are, and the totals for the sidebar, writes it to a file and uploads it to storage,
// where the web app downloads it.
//
// It is gzipped JSON with the same shape as the result of the filter_companies function,
// and the years the map shows:
//
//	{"companies": 917348, "turnover": ..., "employees": ..., "net_result": ..., "debts": ...,
//	 "lon": [...], "lat": [...], "n": [...], "year": 2025, "years": [2021, ..., 2025]}
//
// lon and lat are in micro-degrees, sorted by longitude then latitude, and each is stored
// as the difference from the previous location (the first from 0): small numbers that
// compress far better than the coordinates. n is the number of companies at each location.
//
// The most recent year is snapshot.json.gz, which the web app loads first; each past year
// is next to it with the year in its name, snapshot-2024.json.gz.
package snapshot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
	"github.com/klauspost/compress/gzip"
)

type snapshotJSON struct {
	TotalCompanies int64   `json:"companies"`
	TotalTurnover  int64   `json:"turnover"`
	TotalEmployees int64   `json:"employees"`
	TotalNetResult int64   `json:"net_result"`
	TotalDebts     int64   `json:"debts"` // RON, from the filter copy's thousands
	LonDeltas      []int32 `json:"lon"`
	LatDeltas      []int32 `json:"lat"`
	CompanyCounts  []int32 `json:"n"`
	Year           int16   `json:"year"`
	Years          []int16 `json:"years"`
}

// encode serializes and compresses the locations of year, which must be sorted by longitude
// then latitude.
func encode(locations []repository.MapLocation, year int16, years []int16) ([]byte, error) {
	snapshotDocument := snapshotJSON{
		LonDeltas:     make([]int32, len(locations)),
		LatDeltas:     make([]int32, len(locations)),
		CompanyCounts: make([]int32, len(locations)),
		Year:          year,
		Years:         years,
	}
	var previousLocation repository.MapLocation
	for i, location := range locations {
		snapshotDocument.LonDeltas[i], snapshotDocument.LatDeltas[i], snapshotDocument.CompanyCounts[i] = location.Lon-previousLocation.Lon, location.Lat-previousLocation.Lat, location.Companies
		snapshotDocument.TotalCompanies += int64(location.Companies)
		snapshotDocument.TotalTurnover += location.Turnover
		snapshotDocument.TotalEmployees += location.Employees
		snapshotDocument.TotalNetResult += location.NetResult
		snapshotDocument.TotalDebts += location.Debts * 1000
		previousLocation = location
	}
	jsonBytes, err := json.Marshal(snapshotDocument)
	if err != nil {
		return nil, err
	}
	var gzipBuffer bytes.Buffer
	gzipWriter, err := gzip.NewWriterLevel(&gzipBuffer, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := gzipWriter.Write(jsonBytes); err != nil {
		return nil, err
	}
	if err := gzipWriter.Close(); err != nil {
		return nil, err
	}
	return gzipBuffer.Bytes(), nil
}

// Publish writes the snapshot of each year in the filter copy next to snapshotPath, the
// most recent at snapshotPath itself, and uploads them to storage, when there is one.
func Publish(ctx context.Context, repo *repository.Repository, snapshotPath string, storage Storage) error {
	years, err := repo.MapYears(ctx)
	if err != nil {
		return err
	}
	if len(years) == 0 {
		return fmt.Errorf("the filter copy is empty: run the import first")
	}
	if storage == nil {
		fmt.Println("    not uploaded: no storage is set (SUPABASE_SECRET_KEY, or with BACKEND=neon the AWS_* variables of neon/.env)")
	}
	latestYear := years[len(years)-1]
	for _, year := range years {
		locations, err := repo.MapLocations(ctx, year)
		if err != nil {
			return err
		}
		gzippedSnapshot, err := encode(locations, year, years)
		if err != nil {
			return err
		}
		snapshotName := filepath.Base(snapshotPath)
		if year != latestYear {
			snapshotName = yearName(snapshotName, year)
		}
		yearPath := filepath.Join(filepath.Dir(snapshotPath), snapshotName)
		if err := replaceFile(yearPath, gzippedSnapshot); err != nil {
			return err
		}
		fmt.Printf("    %d: %d locations, %.1f MB, written to %s\n", year, len(locations), float64(len(gzippedSnapshot))/(1<<20), yearPath)
		if storage == nil {
			continue
		}
		objectName := snapshotObject
		if year != latestYear {
			objectName = yearName(snapshotObject, year)
		}
		if err := storage.Upload(ctx, objectName, gzippedSnapshot); err != nil {
			return err
		}
		fmt.Printf("    uploaded to %s\n", storage.PublicURL(objectName))
	}
	return nil
}

// yearName is the name of a past year's snapshot next to the most recent one, name:
// snapshot.json.gz -> snapshot-2024.json.gz. The web app derives it the same way.
func yearName(name string, year int16) string {
	stem, extensions, _ := strings.Cut(name, ".")
	return fmt.Sprintf("%s-%d.%s", stem, year, extensions)
}

// replaceFile writes fileContents to a file next to path and renames it to path, so an upload
// never picks up half a file.
func replaceFile(path string, fileContents []byte) error {
	tempFile, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tempFile.Name())
	if _, err := tempFile.Write(fileContents); err != nil {
		tempFile.Close()
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}
	return os.Rename(tempFile.Name(), path)
}

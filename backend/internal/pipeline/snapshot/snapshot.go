// Package snapshot is the last step of the pipeline: it builds what the map loads in a
// single request, every location with placed companies, how many there are, and the
// totals for the sidebar, writes it to a file and uploads it to storage, where the web
// app downloads it.
//
// It is gzipped JSON with the same shape as the result of the filter_companies function:
//
//	{"companies": 917348, "turnover": ..., "employees": ...,
//	 "lon": [...], "lat": [...], "n": [...]}
//
// lon and lat are in micro-degrees, sorted by longitude then latitude, and each is stored
// as the difference from the previous location (the first from 0): small numbers that
// compress far better than the coordinates. n is the number of companies at each location.
package snapshot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
	"github.com/klauspost/compress/gzip"
)

type snapshotJSON struct {
	TotalCompanies int64   `json:"companies"`
	TotalTurnover  int64   `json:"turnover"`
	TotalEmployees int64   `json:"employees"`
	LonDeltas      []int32 `json:"lon"`
	LatDeltas      []int32 `json:"lat"`
	CompanyCounts  []int32 `json:"n"`
}

// encode serializes and compresses locations, which must be sorted by longitude then
// latitude.
func encode(locations []repository.MapLocation) ([]byte, error) {
	snapshotDocument := snapshotJSON{
		LonDeltas:     make([]int32, len(locations)),
		LatDeltas:     make([]int32, len(locations)),
		CompanyCounts: make([]int32, len(locations)),
	}
	var previousLocation repository.MapLocation
	for i, location := range locations {
		snapshotDocument.LonDeltas[i], snapshotDocument.LatDeltas[i], snapshotDocument.CompanyCounts[i] = location.Lon-previousLocation.Lon, location.Lat-previousLocation.Lat, location.Companies
		snapshotDocument.TotalCompanies += int64(location.Companies)
		snapshotDocument.TotalTurnover += location.Turnover
		snapshotDocument.TotalEmployees += location.Employees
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

// Publish writes the snapshot of the filter copy to snapshotPath and uploads it to storage,
// when there is one.
func Publish(ctx context.Context, repo *repository.Repository, snapshotPath string, storage Storage) error {
	locations, err := repo.MapLocations(ctx)
	if err != nil {
		return err
	}
	gzippedSnapshot, err := encode(locations)
	if err != nil {
		return err
	}
	if err := replaceFile(snapshotPath, gzippedSnapshot); err != nil {
		return err
	}
	fmt.Printf("    %d locations, %.1f MB, written to %s\n", len(locations), float64(len(gzippedSnapshot))/(1<<20), snapshotPath)

	if storage == nil {
		fmt.Println("    not uploaded: no storage is set (SUPABASE_SECRET_KEY, or with BACKEND=neon the AWS_* variables of neon/.env)")
		return nil
	}
	if err := storage.Upload(ctx, gzippedSnapshot); err != nil {
		return err
	}
	fmt.Printf("    uploaded to %s\n", storage.PublicURL())
	return nil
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

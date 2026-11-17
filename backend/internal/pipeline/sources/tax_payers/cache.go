package tax_payers

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/klauspost/compress/gzip"
)

// cache keeps each of ANAF's answers whole, gzipped, in a file named after when it was asked
// and about which CUIs: 2026-11-12T101502-<first CUI>-<count>.json.gz.
type cache struct {
	directory string
}

const cacheFileTime = "2006-01-02T150405"

var cacheFileName = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})T\d{6}-\d+-\d+\.json\.gz$`)

// write goes through a temporary file, so an interrupted run never leaves half a file.
func (cache cache) write(askedAt time.Time, cuis []int32, body []byte) error {
	if err := os.MkdirAll(cache.directory, 0o755); err != nil {
		return err
	}
	var gzipped bytes.Buffer
	gzipWriter := gzip.NewWriter(&gzipped)
	if _, err := gzipWriter.Write(body); err != nil {
		return err
	}
	if err := gzipWriter.Close(); err != nil {
		return err
	}
	fileName := fmt.Sprintf("%s-%d-%d.json.gz", askedAt.In(bucharest).Format(cacheFileTime), cuis[0], len(cuis))
	tempFile, err := os.CreateTemp(cache.directory, fileName+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tempFile.Name())
	if _, err := tempFile.Write(gzipped.Bytes()); err != nil {
		tempFile.Close()
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}
	return os.Rename(tempFile.Name(), filepath.Join(cache.directory, fileName))
}

// load returns each CUI's record from the newest answer about it.
func (cache cache) load() (map[int32]record, error) {
	directoryEntries, err := os.ReadDir(cache.directory)
	if os.IsNotExist(err) {
		return map[int32]record{}, nil
	} else if err != nil {
		return nil, err
	}
	var fileNames []string
	for _, directoryEntry := range directoryEntries {
		if cacheFileName.MatchString(directoryEntry.Name()) {
			fileNames = append(fileNames, directoryEntry.Name())
		}
	}
	slices.Sort(fileNames) // oldest first, so newer records replace older ones

	records := map[int32]record{}
	for _, fileName := range fileNames {
		fileRecords, err := readCacheFile(cache.directory, fileName)
		if err != nil {
			return nil, err
		}
		maps.Copy(records, fileRecords)
	}
	return records, nil
}

func readCacheFile(directory, fileName string) (map[int32]record, error) {
	cacheFile, err := os.Open(filepath.Join(directory, fileName))
	if err != nil {
		return nil, err
	}
	defer cacheFile.Close()
	gzipReader, err := gzip.NewReader(cacheFile)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fileName, err)
	}
	body, err := io.ReadAll(gzipReader)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fileName, err)
	}
	found, notFound, err := parseResponse(body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fileName, err)
	}
	fileDate := cacheFileName.FindStringSubmatch(fileName)[1]
	return answerRecords(found, notFound, fileDate), nil
}

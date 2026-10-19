package ingest

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/models"
)

// LoadFinancials reads all 2025 balance sheet files in the directory and returns a map[cui]*FinancialRecord
func LoadFinancials(dir string) (map[int64]*models.FinancialRecord, error) {
	result := make(map[int64]*models.FinancialRecord, 1000000)

	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read financials dir %s: %w", dir, err)
	}

	for _, file := range files {
		if file.IsDir() {
			continue
		}
		name := strings.ToUpper(file.Name())
		if !strings.HasSuffix(name, ".TXT") && !strings.HasSuffix(name, ".CSV") {
			continue
		}
		// Process 2025 financial files
		if strings.Contains(name, "2025") {
			filePath := filepath.Join(dir, file.Name())
			fileRecords, err := ParseFinancialFile(filePath)
			if err != nil {
				return nil, fmt.Errorf("parse %s: %w", filePath, err)
			}
			for cui, rec := range fileRecords {
				result[cui] = rec
			}
			fmt.Printf("Loaded %d records from %s\n", len(fileRecords), file.Name())
		}
	}

	return result, nil
}

// ParseFinancialFile reads a single financial balance sheet file and returns a map of CUI to FinancialRecord.
func ParseFinancialFile(filePath string) (map[int64]*models.FinancialRecord, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, 2*1024*1024)
	records := make(map[int64]*models.FinancialRecord)

	// Read header line
	headerLine, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	_ = headerLine

	for {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			if err == io.EOF {
				break
			}
			continue
		}

		parts := strings.Split(line, ",")
		if len(parts) < 22 {
			if err == io.EOF {
				break
			}
			continue
		}

		cui, errCui := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
		if errCui != nil || cui <= 0 {
			if err == io.EOF {
				break
			}
			continue
		}

		caenRaw := strings.TrimSpace(parts[1])
		caenCode := formatCaenCode(caenRaw)

		rec := &models.FinancialRecord{
			CUI:               cui,
			CaenCode:          caenCode,
			ActiveImobilizate: parseInt64(parts[2]),
			ActiveCirculante:  parseInt64(parts[3]),
			Stocuri:           parseInt64(parts[4]),
			Creante:           parseInt64(parts[5]),
			CasaBanci:         parseInt64(parts[6]),
			CheltuieliAvans:   parseInt64(parts[7]),
			Datorii:           parseInt64(parts[8]),
			VenituriAvans:     parseInt64(parts[9]),
			Provizioane:       parseInt64(parts[10]),
			Capitaluri:        parseInt64(parts[11]),
			CapitalVarsat:     parseInt64(parts[12]),
			PatrimoniuRegiei:  parseInt64(parts[13]),
			CifraAfaceri:      parseInt64(parts[14]),
			VenituriTotale:    parseInt64(parts[15]),
			CheltuieliTotale:  parseInt64(parts[16]),
			ProfitBrut:        parseInt64(parts[17]),
			PierdereBruta:     parseInt64(parts[18]),
			ProfitNet:         parseInt64(parts[19]),
			PierdereNeta:      parseInt64(parts[20]),
			NumarSalariati:    int32(parseInt64(parts[21])),
		}

		records[cui] = rec

		if err == io.EOF {
			break
		}
	}

	return records, nil
}

func parseInt64(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	val, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return val
}

func formatCaenCode(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	// If numeric and less than 4 digits, pad with leading zeros (e.g. 111 -> 0111)
	if val, err := strconv.Atoi(raw); err == nil && len(raw) < 4 {
		return fmt.Sprintf("%04d", val)
	}
	return raw
}

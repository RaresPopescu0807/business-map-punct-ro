package ingest

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/models"
)

type ONRCStreamOptions struct {
	// If true, only imports companies found in 2025 financials + active PFAs/IIs
	FilterActiveOnly bool
	// If true, strictly imports only companies with 2025 financial statements (ANAF balance sheets)
	FinancialsOnly bool
}

// StreamONRC reads od_firme.csv line by line and passes processed Company structs to callback
func StreamONRC(
	csvPath string,
	financials map[int64]*models.FinancialRecord,
	opts ONRCStreamOptions,
	handler func(company *models.Company) error,
) (totalRead int64, matchedCount int64, err error) {
	file, err := os.Open(csvPath)
	if err != nil {
		return 0, 0, fmt.Errorf("open ONRC file: %w", err)
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, 4*1024*1024)

	// Read header line
	headerLine, err := reader.ReadString('\n')
	if err != nil {
		return 0, 0, fmt.Errorf("read header: %w", err)
	}
	_ = headerLine

	// Track seen CUIs to eliminate duplicates in ONRC history
	seenCUIs := make(map[int64]bool, 1500000)

	for {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return totalRead, matchedCount, err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			if err == io.EOF {
				break
			}
			continue
		}

		totalRead++

		parts := strings.Split(line, "^")
		if len(parts) < 17 {
			if err == io.EOF {
				break
			}
			continue
		}

		cuiStr := strings.TrimSpace(parts[1])
		cui, errCui := strconv.ParseInt(cuiStr, 10, 64)
		if errCui != nil || cui <= 0 {
			if err == io.EOF {
				break
			}
			continue
		}

		// Avoid duplicate processing if ONRC has multiple entries for the same CUI
		if seenCUIs[cui] {
			if err == io.EOF {
				break
			}
			continue
		}

		formaJuridica := strings.ToUpper(strings.TrimSpace(parts[5]))
		fin, hasFinancials := financials[cui]

		// Filtering logic:
		if opts.FinancialsOnly {
			if !hasFinancials {
				if err == io.EOF {
					break
				}
				continue
			}
		} else if opts.FilterActiveOnly {
			isPFA := formaJuridica == "PFA" || formaJuridica == "II" || formaJuridica == "IF"
			stare := strings.ToUpper(strings.TrimSpace(parts[4]))
			isActivePFA := isPFA && (stare == "INREGISTRAT" || stare == "INREGISTRARE" || stare == "AUTORIZAT")
			if !hasFinancials && !isActivePFA {
				if err == io.EOF {
					break
				}
				continue
			}
		}

		seenCUIs[cui] = true
		matchedCount++

		denumire := strings.TrimSpace(parts[2])
		nrRegCom := strings.TrimSpace(parts[3])
		stare := strings.TrimSpace(parts[4])

		var dataInm *time.Time
		dataInmStr := strings.TrimSpace(parts[6])
		if len(dataInmStr) >= 10 {
			if t, errDate := time.Parse("02.01.2006", dataInmStr[:10]); errDate == nil {
				dataInm = &t
			}
		}

		judet := strings.TrimSpace(parts[8])
		sectorStr := strings.TrimSpace(parts[9])
		localitate := strings.TrimSpace(parts[10])
		strada := strings.TrimSpace(parts[11])
		numar := strings.TrimSpace(parts[12])
		bloc := strings.TrimSpace(parts[13])
		scara := strings.TrimSpace(parts[14])
		etaj := strings.TrimSpace(parts[15])
		ap := strings.TrimSpace(parts[16])
		codPostal := ""
		if len(parts) > 17 {
			codPostal = strings.TrimSpace(parts[17])
		}

		var sectorNum *int16
		if sectorStr != "" {
			if s, errSec := strconv.ParseInt(sectorStr, 10, 16); errSec == nil && s >= 1 && s <= 6 {
				sec16 := int16(s)
				sectorNum = &sec16
			}
		}

		comp := &models.Company{
			CUI:               cui,
			Denumire:          denumire,
			NrRegCom:          nrRegCom,
			Stare:             stare,
			FormaJuridica:     formaJuridica,
			DataInmatriculare: dataInm,
			Judet:             judet,
			Localitate:        localitate,
			Strada:            strada,
			NumarStrada:       numar,
			Bloc:              bloc,
			Scara:             scara,
			Etaj:              etaj,
			Apartament:        ap,
			CodPostal:         codPostal,
			Sector:            sectorNum,
			AdresaCompleta:    buildFullAddress(judet, localitate, strada, numar, bloc, scara, ap),
			HasFinancials:     hasFinancials,
		}

		if hasFinancials {
			if fin.CaenCode != "" {
				comp.CaenCode = &fin.CaenCode
			}
			comp.CifraAfaceri = fin.CifraAfaceri
			comp.ProfitNet = fin.ProfitNet
			comp.PierdereNeta = fin.PierdereNeta
			comp.NumarSalariati = fin.NumarSalariati
			comp.AnFinanciar = 2025
		}

		if err := handler(comp); err != nil {
			return totalRead, matchedCount, err
		}

		if err == io.EOF {
			break
		}
	}

	return totalRead, matchedCount, nil
}

func buildFullAddress(judet, localitate, strada, numar, bloc, scara, ap string) string {
	var parts []string
	if judet != "" {
		parts = append(parts, "Jud. "+judet)
	}
	if localitate != "" {
		parts = append(parts, localitate)
	}
	if strada != "" {
		parts = append(parts, "Str. "+strada)
	}
	if numar != "" {
		parts = append(parts, "Nr. "+numar)
	}
	if bloc != "" {
		parts = append(parts, "Bl. "+bloc)
	}
	if scara != "" {
		parts = append(parts, "Sc. "+scara)
	}
	if ap != "" {
		parts = append(parts, "Ap. "+ap)
	}
	return strings.Join(parts, ", ")
}

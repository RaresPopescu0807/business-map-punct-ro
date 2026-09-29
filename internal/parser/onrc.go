package parser

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geocoder"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/models"
)

type ONRCStreamOptions struct {
	// If true, only imports companies found in 2025 financials + active PFAs/IIs
	FilterActiveOnly bool
}

// StreamONRC reads od_firme.csv line by line and passes processed Company structs to callback
func StreamONRC(
	csvPath string,
	financials map[int64]*models.FinancialRecord,
	geo *geocoder.LocalitatiGeocoder,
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
		// Keep if:
		// 1. Has financial statements in 2025
		// 2. OR is a PFA / II / IF (Persoană Fizică Autorizată, Întreprindere Individuală, Întreprindere Familială)
		if opts.FilterActiveOnly {
			isIndependent := formaJuridica == "PFA" || formaJuridica == "II" || formaJuridica == "IF" || formaJuridica == "PF"
			if !hasFinancials && !isIndependent {
				if err == io.EOF {
					break
				}
				continue
			}
		}

		seenCUIs[cui] = true

		denumire := strings.TrimSpace(parts[0])
		nrRegCom := strings.TrimSpace(parts[2])
		dataInmatriculareStr := strings.TrimSpace(parts[3])
		euid := strings.TrimSpace(parts[4])

		var dataInmatriculare *time.Time
		if t, err := time.Parse("02/01/2006", dataInmatriculareStr); err == nil {
			dataInmatriculare = &t
		}

		judet := strings.TrimSpace(parts[7])
		localitate := strings.TrimSpace(parts[8])
		strada := strings.TrimSpace(parts[9])
		numarStrada := strings.TrimSpace(parts[10])
		bloc := strings.TrimSpace(parts[11])
		scara := strings.TrimSpace(parts[12])
		etaj := strings.TrimSpace(parts[13])
		apartament := strings.TrimSpace(parts[14])
		codPostal := strings.TrimSpace(parts[15])

		var sector *int16
		if sVal, err := strconv.ParseInt(strings.TrimSpace(parts[16]), 10, 16); err == nil && sVal >= 1 && sVal <= 6 {
			s := int16(sVal)
			sector = &s
		}

		// Build complete readable address
		adresaCompleta := buildFullAddress(judet, localitate, strada, numarStrada, bloc, scara, apartament)

		// Geocode
		var lat, lon *float64
		if geo != nil {
			if latitude, longitude, ok := geo.Lookup(judet, localitate, sector, codPostal, cui); ok {
				lat = &latitude
				lon = &longitude
			}
		}

		comp := &models.Company{
			CUI:               cui,
			Denumire:          denumire,
			NrRegCom:          nrRegCom,
			EUID:              euid,
			FormaJuridica:     formaJuridica,
			DataInmatriculare: dataInmatriculare,
			Stare:             "FUNCTIONARE",
			AdresaCompleta:    adresaCompleta,
			Judet:             judet,
			Localitate:        localitate,
			Strada:            strada,
			NumarStrada:       numarStrada,
			Bloc:              bloc,
			Scara:             scara,
			Etaj:              etaj,
			Apartament:        apartament,
			CodPostal:         codPostal,
			Sector:            sector,
			Latitude:          lat,
			Longitude:         lon,
			AnFinanciar:       2025,
		}

		if hasFinancials && fin != nil {
			comp.HasFinancials = true
			if fin.CaenCode != "" {
				code := fin.CaenCode
				comp.CaenCode = &code
			}
			comp.CifraAfaceri = fin.CifraAfaceri
			comp.VenituriTotale = fin.VenituriTotale
			comp.CheltuieliTotale = fin.CheltuieliTotale
			comp.ProfitNet = fin.ProfitNet
			comp.PierdereNeta = fin.PierdereNeta
			comp.NumarSalariati = fin.NumarSalariati
			comp.ActiveImobilizate = fin.ActiveImobilizate
			comp.ActiveCirculante = fin.ActiveCirculante
			comp.Stocuri = fin.Stocuri
			comp.Creante = fin.Creante
			comp.Datorii = fin.Datorii
			comp.Capitaluri = fin.Capitaluri
		}

		if err := handler(comp); err != nil {
			return totalRead, matchedCount, fmt.Errorf("handle company %d: %w", cui, err)
		}

		matchedCount++

		if err == io.EOF {
			break
		}
	}

	return totalRead, matchedCount, nil
}

func buildFullAddress(judet, localitate, strada, numar, bloc, scara, ap string) string {
	parts := make([]string, 0, 7)
	if strada != "" {
		parts = append(parts, strada)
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
	if localitate != "" {
		parts = append(parts, localitate)
	}
	if judet != "" && judet != "Bucureşti" {
		parts = append(parts, "Jud. "+judet)
	}
	return strings.Join(parts, ", ")
}

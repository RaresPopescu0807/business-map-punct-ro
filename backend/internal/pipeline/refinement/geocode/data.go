package geocode

import (
	"bufio"
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CompanyRow struct {
	CUI       int64
	Denumire  string
	Judet     string
	Loc       string
	Strada    string
	Numar     string
	Adresa    string
	CodPostal string
	Sector    *int16
}

type ResolvedStreetPoint struct {
	pt    geo.Point
	sursa string
	zip   string
}

// LoadMaxStreetNumbers queries nationwide maximum street house numbers per street from the database.
func LoadMaxStreetNumbers(ctx context.Context, pool *pgxpool.Pool) (map[string]float64, error) {
	fmt.Println("📥 Loading nationwide max house numbers per street from DB...")
	startTime := time.Now()

	rows, err := pool.Query(ctx, `
		SELECT judet, localitate, strada, MAX(NULLIF(regexp_replace(numar_strada, '[^0-9]', '', 'g'), '')::int)
		FROM public.companies
		WHERE strada != '' AND numar_strada ~ '[0-9]'
		GROUP BY judet, localitate, strada;
	`)
	if err != nil {
		return nil, fmt.Errorf("query max street numbers: %w", err)
	}
	defer rows.Close()

	onrcMaxNumbers := make(map[string]float64, 300000)
	for rows.Next() {
		var countyRaw, localityRaw, streetRaw string
		var maxHouseNumber *int
		if err := rows.Scan(&countyRaw, &localityRaw, &streetRaw, &maxHouseNumber); err == nil && maxHouseNumber != nil && *maxHouseNumber > 0 {
			maxNumberFloat := float64(*maxHouseNumber)
			county := geo.CleanText(countyRaw)
			for _, candidateCity := range geo.GetCandidateCities(localityRaw) {
				for _, streetVariant := range normalizeStreetVariants(streetRaw) {
					key := county + "|" + candidateCity + "|" + streetVariant
					if maxNumberFloat > onrcMaxNumbers[key] {
						onrcMaxNumbers[key] = maxNumberFloat
					}
				}
			}
		}
	}
	fmt.Printf("✅ Loaded nationwide street max numbers (%d indexed) in %v\n", len(onrcMaxNumbers), time.Since(startTime).Round(time.Millisecond))
	return onrcMaxNumbers, nil
}

// LoadTargetCompanies queries target companies to geocode (outliers, unlocated, or all).
func LoadTargetCompanies(ctx context.Context, pool *pgxpool.Pool, countyLookup *geo.CountyLookup, all bool, limit int64) ([]CompanyRow, error) {
	fmt.Println("📥 Loading target companies from DB...")
	startTime := time.Now()
	targetCUIs := make(map[int64]bool, 500000)

	// Check if a staging file already exists to resume previous run
	if stagingFile, err := os.Open(geo.ResolvePath("data/geocoding_results_staging.csv")); err == nil {
		scanner := bufio.NewScanner(stagingFile)
		scanner.Scan() // skip header
		for scanner.Scan() {
			line := scanner.Text()
			commaIdx := strings.Index(line, ",")
			if commaIdx > 0 {
				if cui, parseErr := strconv.ParseInt(line[:commaIdx], 10, 64); parseErr == nil {
					targetCUIs[cui] = true
				}
			}
		}
		stagingFile.Close()
		fmt.Printf("   • Loaded %d CUIs from staging file\n", len(targetCUIs))
	}

	// Audit all existing DB coordinates for county outliers
	fmt.Println("   • Auditing all DB coordinates to catch any pre-existing county outliers...")
	coordRows, err := pool.Query(ctx, `SELECT cui, judet, latitude, longitude FROM public.companies WHERE latitude != 0 AND longitude != 0;`)
	if err == nil {
		outlierCount := 0
		for coordRows.Next() {
			var cui int64
			var county string
			var latMicro, lonMicro int
			if err := coordRows.Scan(&cui, &county, &latMicro, &lonMicro); err == nil {
				point := geo.Point{Lat: float64(latMicro) / 1e6, Lon: float64(lonMicro) / 1e6}
				if isCountyMismatch(countyLookup, point, county) {
					if !targetCUIs[cui] {
						targetCUIs[cui] = true
						outlierCount++
					}
				}
			}
		}
		coordRows.Close()
		if outlierCount > 0 {
			fmt.Printf("   • Added %d additional pre-existing outlier companies (Total targets: %d)\n", outlierCount, len(targetCUIs))
		}
	}

	// Catch default Piata Unirii coordinates that have explicit street addresses
	uniriiRows, err := pool.Query(ctx, `SELECT cui FROM public.companies WHERE latitude = 44426767 AND longitude = 26102538 AND COALESCE(strada, '') != '';`)
	if err == nil {
		uniriiExtra := 0
		for uniriiRows.Next() {
			var cui int64
			if err := uniriiRows.Scan(&cui); err == nil {
				if !targetCUIs[cui] {
					targetCUIs[cui] = true
					uniriiExtra++
				}
			}
		}
		uniriiRows.Close()
		if uniriiExtra > 0 {
			fmt.Printf("   • Added %d companies from Piata Unirii with streets (Total targets: %d)\n", uniriiExtra, len(targetCUIs))
		}
	}

	// Query unlocated companies if no specific target list was identified
	if len(targetCUIs) == 0 && !all {
		fmt.Println("   • Querying unlocated companies (latitude=0 OR longitude=0)...")
		unlocatedRows, err := pool.Query(ctx, `SELECT cui FROM public.companies WHERE latitude = 0 OR longitude = 0;`)
		if err == nil {
			unlocatedCount := 0
			for unlocatedRows.Next() {
				var cui int64
				if err := unlocatedRows.Scan(&cui); err == nil {
					targetCUIs[cui] = true
					unlocatedCount++
				}
			}
			unlocatedRows.Close()
			if unlocatedCount > 0 {
				fmt.Printf("   • Added %d unlocated companies (Total targets: %d)\n", unlocatedCount, len(targetCUIs))
			}
		}
	}

	var companies []CompanyRow
	var lastCUI int64

	for {
		batchRows, err := pool.Query(ctx, `
			SELECT cui, denumire, judet, localitate, COALESCE(strada, ''), COALESCE(numar_strada, ''), COALESCE(adresa_completa, ''), COALESCE(cod_postal, ''), sector
			FROM public.companies
			WHERE cui > $1
			ORDER BY cui ASC
			LIMIT 100000;
		`, lastCUI)
		if err != nil {
			return nil, fmt.Errorf("query target companies: %w", err)
		}

		batchCount := 0
		for batchRows.Next() {
			var company CompanyRow
			_ = batchRows.Scan(&company.CUI, &company.Denumire, &company.Judet, &company.Loc, &company.Strada, &company.Numar, &company.Adresa, &company.CodPostal, &company.Sector)
			if all || targetCUIs[company.CUI] {
				companies = append(companies, company)
				if limit > 0 && int64(len(companies)) >= limit {
					batchRows.Close()
					break
				}
			}
			lastCUI = company.CUI
			batchCount++
		}
		batchRows.Close()
		if (limit > 0 && int64(len(companies)) >= limit) || batchCount < 100000 {
			break
		}
	}
	fmt.Printf("✅ Loaded %d target companies from DB in %v\n", len(companies), time.Since(startTime).Round(time.Millisecond))
	return companies, nil
}

func isCountyMismatch(countyLookup *geo.CountyLookup, point geo.Point, county string) bool {
	if point.Lat == 0 && point.Lon == 0 {
		return true
	}
	matchedCounty := countyLookup.FindCounty(point)
	if matchedCounty != "" {
		return matchedCounty != geo.CleanText(county)
	}
	return false
}

// LoadAdrComplectare loads raw column 17 (ADR_COMPLETARE) from od_firme.csv.
func LoadAdrComplectare(filePath string) map[int64]string {
	filePath = geo.ResolvePath(filePath)
	fmt.Println("📥 Loading raw column 17 (ADR_COMPLETARE) from od_firme.csv...")
	startTime := time.Now()
	supplementalAddressMap := make(map[int64]string, 600000)

	csvFile, err := os.Open(filePath)
	if err != nil {
		fmt.Printf("⚠️ Could not open od_firme.csv: %v\n", err)
		return supplementalAddressMap
	}
	defer csvFile.Close()

	reader := bufio.NewReaderSize(csvFile, 64*1024)
	for {
		line, readErr := reader.ReadString('\n')
		if len(line) > 0 {
			fields := strings.Split(line, "^")
			if len(fields) > 17 {
				extraAddress := strings.TrimSpace(fields[17])
				if extraAddress != "" {
					cui, parseErr := strconv.ParseInt(fields[1], 10, 64)
					if parseErr == nil {
						supplementalAddressMap[cui] = extraAddress
					}
				}
			}
		}
		if readErr != nil {
			break
		}
	}
	fmt.Printf("✅ Loaded %d ADR_COMPLETARE entries in %v\n", len(supplementalAddressMap), time.Since(startTime).Round(time.Millisecond))
	return supplementalAddressMap
}

// LoadResolvedStreets loads resolved streets and landmarks from data/strazi_rezolvate.csv.
func LoadResolvedStreets(filePath string) map[string]ResolvedStreetPoint {
	filePath = geo.ResolvePath(filePath)
	fmt.Println("📥 Loading resolved streets and landmarks from data/strazi_rezolvate.csv...")
	startTime := time.Now()
	resolvedStreetsMap := make(map[string]ResolvedStreetPoint, 150000)

	csvFile, err := os.Open(filePath)
	if err != nil {
		fmt.Printf("⚠️ Could not open strazi_rezolvate.csv: %v\n", err)
		return resolvedStreetsMap
	}
	defer csvFile.Close()

	csvReader := csv.NewReader(csvFile)
	_, _ = csvReader.Read() // skip header
	for {
		record, readErr := csvReader.Read()
		if readErr != nil {
			break
		}
		if len(record) >= 8 {
			county := geo.CleanText(record[1])
			locality := geo.CleanText(record[2])
			street := geo.CleanText(record[3])
			latitude, _ := strconv.ParseFloat(record[5], 64)
			longitude, _ := strconv.ParseFloat(record[6], 64)
			if latitude != 0 && longitude != 0 {
				resolvedPoint := ResolvedStreetPoint{
					pt:    geo.Point{Lat: latitude, Lon: longitude},
					sursa: record[7],
					zip:   record[4],
				}
				resolvedStreetsMap[county+"|"+locality+"|"+street] = resolvedPoint
				for _, candidateCity := range geo.GetCandidateCities(record[2]) {
					resolvedStreetsMap[county+"|"+candidateCity+"|"+street] = resolvedPoint
				}
				for _, streetVariant := range normalizeStreetVariants(record[3]) {
					resolvedStreetsMap[county+"|"+locality+"|"+streetVariant] = resolvedPoint
					for _, candidateCity := range geo.GetCandidateCities(record[2]) {
						resolvedStreetsMap[county+"|"+candidateCity+"|"+streetVariant] = resolvedPoint
					}
				}
			}
		}
	}
	fmt.Printf("✅ Loaded resolved streets & landmarks (%d indexed) in %v\n", len(resolvedStreetsMap), time.Since(startTime).Round(time.Millisecond))
	return resolvedStreetsMap
}

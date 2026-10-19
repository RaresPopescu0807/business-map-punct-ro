package geocode

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
)

type GeocodeResult struct {
	CUI         int32
	Lat         int32
	Lon         int32
	Status      string
	Description string
}

var bucharestSectorCentroids = map[string]geo.Point{
	"1": {Lat: 44.4750, Lon: 26.0500},
	"2": {Lat: 44.4500, Lon: 26.1300},
	"3": {Lat: 44.4200, Lon: 26.1550},
	"4": {Lat: 44.3850, Lon: 26.1150},
	"5": {Lat: 44.3950, Lon: 26.0600},
	"6": {Lat: 44.4350, Lon: 26.0200},
}

// FallbackResolver resolves companies without high-precision street matches.
type FallbackResolver struct{}

func NewFallbackResolver() *FallbackResolver {
	return &FallbackResolver{}
}

// Resolve handles rural village center fallbacks and urban/Bucharest sector centroids.
func (r *FallbackResolver) Resolve(company CompanyRow, index *OSMSpatialIndex) (GeocodeResult, bool) {
	if geo.IsUrbanLocality(company.Loc) {
		return r.resolveUrbanFallback(company, index)
	}
	return r.resolveRuralFallback(company, index)
}

func (r *FallbackResolver) resolveRuralFallback(company CompanyRow, index *OSMSpatialIndex) (GeocodeResult, bool) {
	candidateCities := geo.GetCandidateCities(company.Loc)
	county := geo.CleanText(company.Judet)

	// Attempt 1: Lookup via candidate cities in village center map
	for _, candidateCity := range candidateCities {
		point, exists := index.VillageCenterMap[county+"|"+candidateCity]
		if exists && index.IsInsideCountyBounds(point, company.Judet) {
			return toResult(company.CUI, point, "VILLAGE_CENTER_FALLBACK", fmt.Sprintf("Rural village center of %s (unmapped street)", company.Loc)), true
		}
	}

	// Attempt 2: Lookup via postal code centroid
	if company.CodPostal != "" {
		cleanedZip := strings.TrimSpace(company.CodPostal)
		point, exists := index.ZipMap[cleanedZip]
		if exists && index.IsInsideCountyBounds(point, company.Judet) {
			return toResult(company.CUI, point, "VILLAGE_CENTER_FALLBACK", fmt.Sprintf("Postal code area %s for village %s", cleanedZip, company.Loc)), true
		}
	}

	// Attempt 3: Parsing compound locality fields (e.g., "Comuna X, Sat Y")
	fields := strings.FieldsFunc(company.Loc, func(r rune) bool {
		return r == ',' || r == ';' || r == '-' || r == '(' || r == ')'
	})
	for _, field := range fields {
		villageName := cleanRuralSettlementName(field)
		if villageName == "" {
			continue
		}
		point, exists := index.VillageCenterMap[county+"|"+villageName]
		if exists && index.IsInsideCountyBounds(point, company.Judet) {
			return toResult(company.CUI, point, "VILLAGE_CENTER_FALLBACK", fmt.Sprintf("Rural village center of %s (unmapped street)", company.Loc)), true
		}
	}

	return GeocodeResult{}, false
}

func (r *FallbackResolver) resolveUrbanFallback(company CompanyRow, index *OSMSpatialIndex) (GeocodeResult, bool) {
	cleanedCounty := geo.CleanText(company.Judet)

	// Bucharest Sector centroid fallback
	if cleanedCounty == "bucuresti" {
		sector := extractBucharestSector(company.Loc, company.Sector)
		if sector != "" {
			point, exists := bucharestSectorCentroids[sector]
			if exists && index.IsInsideCountyBounds(point, company.Judet) {
				return toResult(company.CUI, point, "BUCHAREST_SECTOR_CENTROID", fmt.Sprintf("Administrative centroid of Sector %s Bucharest", sector)), true
			}
		}
	}

	// General urban locality centroid when street is omitted
	if strings.TrimSpace(company.Strada) == "" {
		candidateCities := geo.GetCandidateCities(company.Loc)
		for _, candidateCity := range candidateCities {
			point, exists := index.VillageCenterMap[cleanedCounty+"|"+candidateCity]
			if exists && index.IsInsideCountyBounds(point, company.Judet) {
				return toResult(company.CUI, point, "URBAN_LOCALITY_CENTROID", fmt.Sprintf("Urban locality centroid of %s (unspecified street)", company.Loc)), true
			}
		}
	}

	return GeocodeResult{}, false
}

func extractBucharestSector(locality string, explicitSector *int16) string {
	if explicitSector != nil && *explicitSector >= 1 && *explicitSector <= 6 {
		return fmt.Sprintf("%d", *explicitSector)
	}
	cleanedLocality := geo.CleanText(locality)
	for sector := 1; sector <= 6; sector++ {
		sectorStr := fmt.Sprintf("%d", sector)
		if strings.Contains(cleanedLocality, "sector "+sectorStr) || strings.Contains(cleanedLocality, "sectorul "+sectorStr) {
			return sectorStr
		}
	}
	return ""
}

func cleanRuralSettlementName(field string) string {
	cleaned := geo.CleanText(field)
	if cleaned == "" {
		return ""
	}
	for _, prefix := range []string{"satul ", "sat ", "comuna ", "com ", "loc "} {
		cleaned = strings.TrimPrefix(cleaned, prefix)
	}
	return strings.TrimSpace(cleaned)
}

func toResult(cui int64, point geo.Point, status string, description string) GeocodeResult {
	return GeocodeResult{
		CUI:         int32(cui),
		Lat:         int32(math.Round(point.Lat * 1e6)),
		Lon:         int32(math.Round(point.Lon * 1e6)),
		Status:      status,
		Description: description,
	}
}

// ClampBoundaryOutliers checks points against county boundaries and returns a clamped copy of results alongside the count of clamped points.
func ClampBoundaryOutliers(results []GeocodeResult, companies []CompanyRow, index *OSMSpatialIndex) ([]GeocodeResult, int) {
	clampedResults := make([]GeocodeResult, len(results))
	copy(clampedResults, results)

	outlierClamped := 0
	for i, result := range clampedResults {
		company := companies[i]
		point := geo.Point{Lat: float64(result.Lat) / 1e6, Lon: float64(result.Lon) / 1e6}
		if index.IsInsideCountyBounds(point, company.Judet) {
			continue
		}

		outlierClamped++
		countyCentroid := index.CountyCentroids[geo.CleanText(company.Judet)]
		result.Lat = int32(math.Round(countyCentroid.Lat * 1e6))
		result.Lon = int32(math.Round(countyCentroid.Lon * 1e6))
		result.Status = "COUNTY_CENTROID_BOUND_GUARD"
		result.Description = fmt.Sprintf("Positioned at county centroid of %s (strict boundary guard)", company.Judet)
		clampedResults[i] = result
	}
	return clampedResults, outlierClamped
}

// SaveStagingFile writes geocoded results to a local CSV file.
func SaveStagingFile(stagingPath string, results []GeocodeResult) error {
	stagingPath = geo.ResolvePath(stagingPath)
	fmt.Printf("💾 Saving results to %s...\n", stagingPath)
	stagingFile, err := os.Create(stagingPath)
	if err != nil {
		return fmt.Errorf("create staging file: %w", err)
	}
	defer stagingFile.Close()

	writer := bufio.NewWriterSize(stagingFile, 256*1024)
	writer.WriteString("cui,latitude_micro,longitude_micro,latitude,longitude,status,description\n")
	for _, result := range results {
		fmt.Fprintf(writer, "%d,%d,%d,%.6f,%.6f,%s,\"%s\"\n",
			result.CUI, result.Lat, result.Lon, float64(result.Lat)/1e6, float64(result.Lon)/1e6, result.Status, strings.ReplaceAll(result.Description, "\"", "\"\""))
	}
	writer.Flush()
	fmt.Printf("✅ Saved staging file %s\n", stagingPath)
	return nil
}

package geocode

import (
	"fmt"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
)

type MatchDetail struct {
	Status      string
	Point       geo.Point
	Description string
}

type MatchContext struct {
	Company          CompanyRow
	CUI              int64
	County           string
	City             string
	CleanStreet      string
	CleanNumber      string
	FullAddress      string
	Extra            string
	NormalizedNumber string
	TargetNum        float64
	StreetVariants   []string
	HasStreet        bool
	CandidateCities  []string
	BlockNum         string
	ZoneName         string
	IsZone           bool
}

func NewMatchContext(company CompanyRow, extraAddress string) *MatchContext {
	cleanStreet, cleanNumber := extractEmbeddedNumber(company.Strada, company.Numar)
	if cleanStreet == "" && extraAddress != "" {
		streetFromExtra, numFromExtra := extractEmbeddedNumber(extraAddress, cleanNumber)
		cleanStreet = streetFromExtra
		if cleanNumber == "" && numFromExtra != "" {
			cleanNumber = numFromExtra
		}
	}

	normalizedNumber, targetNum := parseNumber(cleanNumber)
	streetVariants := normalizeStreetVariants(cleanStreet)
	hasStreet := len(streetVariants) > 0

	blockNum := extractBlock(cleanStreet, cleanNumber, company.Adresa)
	zoneName, isZone := extractZone(cleanStreet)
	if !isZone && extraAddress != "" {
		zoneExtra, isZoneExtra := extractZone(extraAddress)
		if isZoneExtra {
			zoneName = zoneExtra
			isZone = true
		}
	}

	return &MatchContext{
		Company:          company,
		CUI:              company.CUI,
		County:           company.Judet,
		City:             company.Loc,
		CleanStreet:      cleanStreet,
		CleanNumber:      cleanNumber,
		FullAddress:      company.Adresa,
		Extra:            extraAddress,
		NormalizedNumber: normalizedNumber,
		TargetNum:        targetNum,
		StreetVariants:   streetVariants,
		HasStreet:        hasStreet,
		CandidateCities:  geo.GetCandidateCities(company.Loc),
		BlockNum:         blockNum,
		ZoneName:         zoneName,
		IsZone:           isZone,
	}
}

// MatchStrategy defines the interface for geocoding priority tiers.
type MatchStrategy interface {
	Name() string
	Match(ctx *MatchContext, index *OSMSpatialIndex, maxNumbers map[string]float64, resolvedStreets map[string]ResolvedStreetPoint) (MatchDetail, bool)
}

// 1. POI Landmark Strategy (Priority 0)
type POIMatchStrategy struct{}

func (s *POIMatchStrategy) Name() string { return "POI Landmark" }

func (s *POIMatchStrategy) Match(ctx *MatchContext, index *OSMSpatialIndex, _ map[string]float64, _ map[string]ResolvedStreetPoint) (MatchDetail, bool) {
	if ctx.HasStreet {
		if match, ok := s.searchPOI(ctx.CleanStreet, ctx, index); ok {
			return match, true
		}
	}
	if ctx.Extra != "" {
		if match, ok := s.searchPOI(ctx.Extra, ctx, index); ok {
			return match, true
		}
	}
	return MatchDetail{}, false
}

func (s *POIMatchStrategy) searchPOI(queryString string, ctx *MatchContext, index *OSMSpatialIndex) (MatchDetail, bool) {
	cleanQuery := geo.CleanText(queryString)
	if cleanQuery == "" || len(cleanQuery) < 3 {
		return MatchDetail{}, false
	}

	queryVariants := s.buildQueryVariants(cleanQuery)
	county := geo.CleanText(ctx.County)

	for _, variant := range queryVariants {
		for _, city := range ctx.CandidateCities {
			if poi, exists := index.POIMap[county+"|"+city+"|"+variant]; exists && index.IsInsideCountyBounds(poi.pt, ctx.County) {
				return MatchDetail{
					Status:      "OSM_LANDMARK_POI",
					Point:       poi.pt,
					Description: fmt.Sprintf("Landmark / tourist complex identified in OSM: %s (%s)", poi.name, city),
				}, true
			}
		}
		if poi, exists := index.POIMap[county+"|"+variant]; exists && index.IsInsideCountyBounds(poi.pt, ctx.County) {
			return MatchDetail{
				Status:      "OSM_LANDMARK_POI",
				Point:       poi.pt,
				Description: fmt.Sprintf("Landmark / complex identified in county %s: %s", ctx.County, poi.name),
			}, true
		}
	}
	return MatchDetail{}, false
}

func (s *POIMatchStrategy) buildQueryVariants(cleanQuery string) []string {
	variants := []string{cleanQuery}
	poiPrefixes := []string{
		"complexul turistic ", "complex turistic ", "complex ",
		"tabara de copii ", "tabara ", "cabana ",
		"parcul industrial ", "parc industrial ",
		"zona industriala ", "zona comerciala ",
	}

	for _, prefix := range poiPrefixes {
		if !strings.HasPrefix(cleanQuery, prefix) {
			continue
		}
		stripped := strings.TrimPrefix(cleanQuery, prefix)
		if len(stripped) <= 2 {
			continue
		}
		variants = append(variants, stripped)
		for _, secondPrefix := range poiPrefixes {
			if strings.HasPrefix(stripped, secondPrefix) {
				doubleStripped := strings.TrimPrefix(stripped, secondPrefix)
				if len(doubleStripped) > 2 {
					variants = append(variants, doubleStripped)
				}
			}
		}
	}
	return variants
}

// 2. Exact Rooftop Strategy (Priority 1)
type ExactRooftopStrategy struct{}

func (s *ExactRooftopStrategy) Name() string { return "Exact Street Rooftop" }

func (s *ExactRooftopStrategy) Match(ctx *MatchContext, index *OSMSpatialIndex, _ map[string]float64, _ map[string]ResolvedStreetPoint) (MatchDetail, bool) {
	if !ctx.HasStreet {
		return MatchDetail{}, false
	}

	county := geo.CleanText(ctx.County)
	for _, city := range ctx.CandidateCities {
		for _, street := range ctx.StreetVariants {
			lookupKey := county + "|" + city + "|" + street + "|" + ctx.NormalizedNumber
			point, exists := index.ExactAddresses[lookupKey]
			if exists && index.IsInsideCountyBounds(point, ctx.County) {
				return MatchDetail{
					Status:      "OSM_ROOFTOP_EXACT",
					Point:       point,
					Description: fmt.Sprintf("Exact building at address: %s %s, %s", street, ctx.CleanNumber, city),
				}, true
			}
		}
	}
	return MatchDetail{}, false
}

// 3. Rural Village Rooftop Strategy (Priority 2)
type RuralVillageRooftopStrategy struct{}

func (s *RuralVillageRooftopStrategy) Name() string { return "Rural Village Rooftop" }

func (s *RuralVillageRooftopStrategy) Match(ctx *MatchContext, index *OSMSpatialIndex, _ map[string]float64, _ map[string]ResolvedStreetPoint) (MatchDetail, bool) {
	if !s.isVillageAddress(ctx) {
		return MatchDetail{}, false
	}

	county := geo.CleanText(ctx.County)

	// Step A: Exact rural house number
	for _, city := range ctx.CandidateCities {
		villageKey := county + "|" + city + "|" + ctx.NormalizedNumber
		point, exists := index.VillageNumbers[villageKey]
		if exists && index.IsInsideCountyBounds(point, ctx.County) {
			return MatchDetail{
				Status:      "OSM_VILLAGE_ROOFTOP",
				Point:       point,
				Description: fmt.Sprintf("Exact house by number in rural village %s, no. %s", city, ctx.CleanNumber),
			}, true
		}
	}

	if ctx.TargetNum <= 0 {
		return MatchDetail{}, false
	}

	// Step B: Interpolate between rural house numbers (reusable helper)
	for _, city := range ctx.CandidateCities {
		series := index.VillageNumberSeries[county+"|"+city]
		point, lower, upper, ok := InterpolateBetweenNumbers(series, ctx.TargetNum, 40)
		if ok && index.IsInsideCountyBounds(point, ctx.County) {
			return MatchDetail{
				Status:      "OSM_INTERPOLATED_NUMBERS",
				Point:       point,
				Description: fmt.Sprintf("Interpolated between rural village houses no. %.0f and no. %.0f in %s", lower.num, upper.num, city),
			}, true
		}
	}

	// Step C: Nearest rural house number (reusable helper)
	for _, city := range ctx.CandidateCities {
		series := index.VillageNumberSeries[county+"|"+city]
		point, closestNum, diff, ok := FindNearestNumberPoint(series, ctx.TargetNum, 4)
		if ok && index.IsInsideCountyBounds(point, ctx.County) {
			return MatchDetail{
				Status:      "OSM_NEAREST_HOUSE_NUM",
				Point:       point,
				Description: fmt.Sprintf("Positioned at closest rural village house no. %.0f in %s (difference of %.0f numbers)", closestNum, city, diff),
			}, true
		}
	}

	return MatchDetail{}, false
}

func (s *RuralVillageRooftopStrategy) isVillageAddress(ctx *MatchContext) bool {
	if !ctx.HasStreet {
		return true
	}
	for _, city := range ctx.CandidateCities {
		for _, street := range ctx.StreetVariants {
			if street == city {
				return true
			}
		}
	}
	return false
}

// 4. Street Number Interpolation Strategy (Priority 3)
type StreetInterpolationStrategy struct{}

func (s *StreetInterpolationStrategy) Name() string { return "Street Number Interpolation" }

func (s *StreetInterpolationStrategy) Match(ctx *MatchContext, index *OSMSpatialIndex, _ map[string]float64, _ map[string]ResolvedStreetPoint) (MatchDetail, bool) {
	if !ctx.HasStreet || ctx.TargetNum <= 0 {
		return MatchDetail{}, false
	}

	county := geo.CleanText(ctx.County)
	for _, city := range ctx.CandidateCities {
		for _, street := range ctx.StreetVariants {
			series := index.StreetNumbers[county+"|"+city+"|"+street]
			point, lower, upper, ok := InterpolateBetweenNumbers(series, ctx.TargetNum, 40)
			if ok && index.IsInsideCountyBounds(point, ctx.County) {
				return MatchDetail{
					Status:      "OSM_INTERPOLATED_NUMBERS",
					Point:       point,
					Description: fmt.Sprintf("Interpolated between street buildings no. %.0f and no. %.0f on %s, %s", lower.num, upper.num, street, city),
				}, true
			}
		}
	}
	return MatchDetail{}, false
}

// 5. Nearest House Number on Street Strategy (Priority 4)
type NearestHouseNumberStrategy struct{}

func (s *NearestHouseNumberStrategy) Name() string { return "Nearest Street Number" }

func (s *NearestHouseNumberStrategy) Match(ctx *MatchContext, index *OSMSpatialIndex, _ map[string]float64, _ map[string]ResolvedStreetPoint) (MatchDetail, bool) {
	if !ctx.HasStreet || ctx.TargetNum <= 0 {
		return MatchDetail{}, false
	}

	maxAllowedDiff := 4.0
	if ctx.TargetNum >= 100 {
		maxAllowedDiff = 8.0
	}

	county := geo.CleanText(ctx.County)
	for _, city := range ctx.CandidateCities {
		for _, street := range ctx.StreetVariants {
			series := index.StreetNumbers[county+"|"+city+"|"+street]
			point, closestNum, diff, ok := FindNearestNumberPoint(series, ctx.TargetNum, maxAllowedDiff)
			if ok && index.IsInsideCountyBounds(point, ctx.County) {
				return MatchDetail{
					Status:      "OSM_NEAREST_HOUSE_NUM",
					Point:       point,
					Description: fmt.Sprintf("Positioned at closest building no. %.0f on %s, %s (difference of %.0f numbers)", closestNum, street, city, diff),
				}, true
			}
		}
	}
	return MatchDetail{}, false
}

// 6. Physical Block Strategy (Priority 5)
type PhysicalBlockStrategy struct{}

func (s *PhysicalBlockStrategy) Name() string { return "Physical Block" }

func (s *PhysicalBlockStrategy) Match(ctx *MatchContext, index *OSMSpatialIndex, _ map[string]float64, _ map[string]ResolvedStreetPoint) (MatchDetail, bool) {
	if !ctx.HasStreet || ctx.BlockNum == "" {
		return MatchDetail{}, false
	}

	county := geo.CleanText(ctx.County)
	for _, city := range ctx.CandidateCities {
		for _, street := range ctx.StreetVariants {
			blockKey := county + "|" + city + "|" + street + "|" + ctx.BlockNum
			point, exists := index.BlockBuildings[blockKey]
			if exists && index.IsInsideCountyBounds(point, ctx.County) {
				return MatchDetail{
					Status:      "OSM_BLOCK_SEARCH",
					Point:       point,
					Description: fmt.Sprintf("Block %s physically identified on %s, %s", strings.ToUpper(ctx.BlockNum), street, city),
				}, true
			}
		}
	}
	return MatchDetail{}, false
}

// 7. Proportional Polyline Placement Strategy (Priority 6)
type PolylineProportionalStrategy struct{}

func (s *PolylineProportionalStrategy) Name() string { return "Polyline Proportional Placement" }

func (s *PolylineProportionalStrategy) Match(ctx *MatchContext, index *OSMSpatialIndex, maxNumbers map[string]float64, _ map[string]ResolvedStreetPoint) (MatchDetail, bool) {
	if !ctx.HasStreet {
		return MatchDetail{}, false
	}

	county := geo.CleanText(ctx.County)
	for _, city := range ctx.CandidateCities {
		for _, street := range ctx.StreetVariants {
			streetKey := county + "|" + city + "|" + street
			polyline, exists := index.StreetPolylines[streetKey]
			if !exists {
				continue
			}

			point, ratio, maxNumber, ok := InterpolateAlongStreet(polyline, ctx.TargetNum, maxNumbers[streetKey])
			if !ok || !index.IsInsideCountyBounds(point, ctx.County) {
				continue
			}

			var description string
			if ctx.TargetNum > 0 {
				description = fmt.Sprintf("Positioned proportionally along curved street axis at %.0f%% of length (no. %.0f of max %.0f) on %s, %s", ratio*100, ctx.TargetNum, maxNumber, street, city)
			} else {
				description = fmt.Sprintf("Positioned at midpoint of street %s, %s (no house number specified in records)", street, city)
			}

			return MatchDetail{
				Status:      "OSM_STREET_POLYLINE_PROPORTIONAL",
				Point:       point,
				Description: description,
			}, true
		}
	}
	return MatchDetail{}, false
}

// 8. Distinctive Token Overlap Polyline Strategy (Priority 6B)
type TokenOverlapPolylineStrategy struct{}

func (s *TokenOverlapPolylineStrategy) Name() string { return "Token Overlap Street Polyline" }

func (s *TokenOverlapPolylineStrategy) Match(ctx *MatchContext, index *OSMSpatialIndex, maxNumbers map[string]float64, _ map[string]ResolvedStreetPoint) (MatchDetail, bool) {
	if !ctx.HasStreet {
		return MatchDetail{}, false
	}

	queryTokens := getDistinctiveTokens(ctx.CleanStreet)
	if len(queryTokens) < 2 {
		return MatchDetail{}, false
	}

	county := geo.CleanText(ctx.County)
	for _, city := range ctx.CandidateCities {
		bestPolyline, bestStreetName, bestRatio := s.findBestTokenMatch(index.CityStreets[county+"|"+city], queryTokens)
		if bestPolyline == nil {
			continue
		}

		point, _, _, ok := InterpolateAlongStreet(bestPolyline, ctx.TargetNum, maxNumbers[county+"|"+city+"|"+geo.CleanText(bestStreetName)])
		if !ok || !index.IsInsideCountyBounds(point, ctx.County) {
			continue
		}

		var description string
		if ctx.TargetNum > 0 {
			description = fmt.Sprintf("Positioned proportionally on historical/equivalent street '%s' (token overlap: %.0f%%) at no. %.0f in %s", bestStreetName, bestRatio*100, ctx.TargetNum, city)
		} else {
			description = fmt.Sprintf("Positioned at midpoint of historical/equivalent street '%s' (token overlap: %.0f%%) in %s", bestStreetName, bestRatio*100, city)
		}

		return MatchDetail{
			Status:      "OSM_STREET_POLYLINE_PROPORTIONAL",
			Point:       point,
			Description: description,
		}, true
	}
	return MatchDetail{}, false
}

func (s *TokenOverlapPolylineStrategy) findBestTokenMatch(streetRefs []cityStreetRef, queryTokens []string) (*StreetPolyline, string, float64) {
	var bestPolyline *StreetPolyline
	var bestStreetName string
	maxRatio := 0.0

	for _, ref := range streetRefs {
		matchCount, ratio := computeTokenOverlap(queryTokens, ref.tokens)
		if matchCount >= 2 && ratio >= 0.66 && ratio > maxRatio {
			maxRatio = ratio
			bestPolyline = ref.sp
			bestStreetName = ref.rawName
		}
	}
	return bestPolyline, bestStreetName, maxRatio
}

// 9. Resolved Streets & Landmarks DB Strategy (Priority 6C)
type ResolvedStreetsDBStrategy struct{}

func (s *ResolvedStreetsDBStrategy) Name() string { return "Resolved Streets DB" }

func (s *ResolvedStreetsDBStrategy) Match(ctx *MatchContext, index *OSMSpatialIndex, _ map[string]float64, resolvedStreets map[string]ResolvedStreetPoint) (MatchDetail, bool) {
	if !ctx.HasStreet {
		return MatchDetail{}, false
	}

	county := geo.CleanText(ctx.County)
	for _, city := range ctx.CandidateCities {
		for _, street := range ctx.StreetVariants {
			resolvedPoint, exists := resolvedStreets[county+"|"+city+"|"+street]
			if exists && index.IsInsideCountyBounds(resolvedPoint.pt, ctx.County) {
				return MatchDetail{
					Status:      "RESOLVED_STREET_DATABASE",
					Point:       resolvedPoint.pt,
					Description: fmt.Sprintf("Street '%s' identified in %s (%s, county %s)", street, city, resolvedPoint.sursa, county),
				}, true
			}
		}
	}
	return MatchDetail{}, false
}

// 10. Locality-Scoped Block Search Fallback (Priority 5B)
type BlockFallbackStrategy struct{}

func (s *BlockFallbackStrategy) Name() string { return "Locality Block Fallback" }

func (s *BlockFallbackStrategy) Match(ctx *MatchContext, index *OSMSpatialIndex, _ map[string]float64, _ map[string]ResolvedStreetPoint) (MatchDetail, bool) {
	if ctx.BlockNum == "" {
		return MatchDetail{}, false
	}

	county := geo.CleanText(ctx.County)
	for _, city := range ctx.CandidateCities {
		if _, isMajor := geo.MajorMunicipalities[city]; isMajor || city == "bucuresti" {
			continue
		}
		point, exists := index.BlockBuildings[county+"|"+city+"|"+ctx.BlockNum]
		if exists && index.IsInsideCountyBounds(point, ctx.County) {
			return MatchDetail{
				Status:      "OSM_BLOCK_SEARCH",
				Point:       point,
				Description: fmt.Sprintf("Block %s identified in locality %s", strings.ToUpper(ctx.BlockNum), city),
			}, true
		}
	}
	return MatchDetail{}, false
}

// 11. Neighborhood Zone Strategy (Priority 6D)
type NeighborhoodZoneStrategy struct{}

func (s *NeighborhoodZoneStrategy) Name() string { return "Neighborhood Zone" }

func (s *NeighborhoodZoneStrategy) Match(ctx *MatchContext, index *OSMSpatialIndex, _ map[string]float64, _ map[string]ResolvedStreetPoint) (MatchDetail, bool) {
	if !ctx.IsZone || ctx.ZoneName == "" {
		return MatchDetail{}, false
	}

	county := geo.CleanText(ctx.County)
	for _, city := range ctx.CandidateCities {
		point, exists := index.NeighborhoodMap[county+"|"+city+"|"+ctx.ZoneName]
		if exists && index.IsInsideCountyBounds(point, ctx.County) {
			return MatchDetail{
				Status:      "OSM_NEIGHBORHOOD_ZONE",
				Point:       point,
				Description: fmt.Sprintf("Neighborhood/zone centroid '%s' identified in %s", strings.ToUpper(ctx.ZoneName), city),
			}, true
		}
	}
	return MatchDetail{}, false
}

// HierarchicalMatcher executes registered MatchStrategy instances in priority order.
type HierarchicalMatcher struct {
	strategies      []MatchStrategy
	maxNumbers      map[string]float64
	resolvedStreets map[string]ResolvedStreetPoint
}

func NewHierarchicalMatcher(maxNumbers map[string]float64, resolvedStreets map[string]ResolvedStreetPoint) *HierarchicalMatcher {
	return &HierarchicalMatcher{
		strategies: []MatchStrategy{
			&POIMatchStrategy{},
			&ExactRooftopStrategy{},
			&RuralVillageRooftopStrategy{},
			&StreetInterpolationStrategy{},
			&NearestHouseNumberStrategy{},
			&PhysicalBlockStrategy{},
			&PolylineProportionalStrategy{},
			&TokenOverlapPolylineStrategy{},
			&ResolvedStreetsDBStrategy{},
			&BlockFallbackStrategy{},
			&NeighborhoodZoneStrategy{},
		},
		maxNumbers:      maxNumbers,
		resolvedStreets: resolvedStreets,
	}
}

// Match iterates through the strategy chain until a strategy succeeds.
func (m *HierarchicalMatcher) Match(ctx *MatchContext, index *OSMSpatialIndex) (MatchDetail, bool) {
	for _, strategy := range m.strategies {
		if detail, ok := strategy.Match(ctx, index, m.maxNumbers, m.resolvedStreets); ok {
			return detail, true
		}
	}
	return MatchDetail{}, false
}

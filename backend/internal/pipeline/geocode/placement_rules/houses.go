package placement_rules

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/places"
)

// The house rules look the address's number up among the house numbers it is on.

// houseNumbersFor returns the house numbers the address's number is looked up among, and where
// they are, for reports: its street's ("Strada Florilor (name match)"), or, when the
// register gives no street or the village's own name, those OSM numbers in the settlement
// without a street ("Lunca, no street"), as villages numbered across the whole village
// are. Nil when there are neither.
func houseNumbersFor(placementQuery *PlacementQuery) (*places.HouseNumbers, string) {
	if placementQuery.MatchedStreet != nil {
		return &placementQuery.MatchedStreet.Section.Houses, fmt.Sprintf("%s (%s)", placementQuery.MatchedStreet.Street.OSMName, placementQuery.MatchedStreet.HowMatched())
	}
	if placementQuery.Settlement == nil {
		return nil, ""
	}
	if registerStreet := placementQuery.RegisterAddress.Street; registerStreet.Kind == address.NoStreet || registerStreet.Kind == address.NamedStreet && registerStreet.NameKey == placementQuery.Settlement.NameKey {
		return &placementQuery.Settlement.HousesWithoutStreet, placementQuery.Settlement.OSMName + ", no street"
	}
	return nil, ""
}

func placeAtHouse(placementQuery *PlacementQuery) (geo.Point, string, bool) {
	houseNumbers, numbersDetail := houseNumbersFor(placementQuery)
	if houseNumbers == nil || placementQuery.RegisterAddress.Number.Key == "" {
		return geo.Point{}, "", false
	}
	numberKeys := []string{placementQuery.RegisterAddress.Number.Key}
	if plainNumberKey := strconv.Itoa(placementQuery.RegisterAddress.Number.Value); plainNumberKey != placementQuery.RegisterAddress.Number.Key && isNumberRange(placementQuery.RegisterAddress.Number.Key) {
		numberKeys = append(numberKeys, plainNumberKey) // "12-14" is the building at 12
	}
	for _, numberKey := range numberKeys {
		if point, ok := samePlace(houseNumbers.Exact(numberKey)); ok {
			return point, fmt.Sprintf("nr. %s, %s", numberKey, numbersDetail), true
		}
	}
	return geo.Point{}, "", false
}

func placeInterpolated(placementQuery *PlacementQuery) (geo.Point, string, bool) {
	houseNumbers, numbersDetail := houseNumbersFor(placementQuery)
	if houseNumbers == nil {
		return geo.Point{}, "", false
	}
	point, detail, ok := interpolate(houseNumbers.Sorted(), placementQuery.RegisterAddress.Number, maxInterpolationGap, maxInterpolationMeters)
	return point, detail + ", " + numbersDetail, ok
}

func placeAtNearestHouse(placementQuery *PlacementQuery) (geo.Point, string, bool) {
	houseNumbers, numbersDetail := houseNumbersFor(placementQuery)
	if houseNumbers == nil {
		return geo.Point{}, "", false
	}
	point, detail, ok := nearestSameSideHouse(houseNumbers.Sorted(), placementQuery.RegisterAddress.Number, maxNearestGap)
	return point, detail + ", " + numbersDetail, ok
}

// interpolate places a number between the nearest lower and higher houses on the same
// side, when they are close in number and in distance.
func interpolate(sortedHouses []places.House, registerNumber address.Number, maxNumberGap int, maxNeighbourMeters float64) (geo.Point, string, bool) {
	if registerNumber.Value == 0 {
		return geo.Point{}, "", false
	}
	var lowerHouse, upperHouse *places.House
	for i := range sortedHouses {
		house := &sortedHouses[i]
		if house.NumberValue%2 != registerNumber.Value%2 {
			continue
		}
		if house.NumberValue < registerNumber.Value {
			lowerHouse = house
		} else if house.NumberValue > registerNumber.Value && upperHouse == nil {
			upperHouse = house
		}
	}
	if lowerHouse == nil || upperHouse == nil || upperHouse.NumberValue-lowerHouse.NumberValue > maxNumberGap ||
		geo.DistanceMeters(lowerHouse.Point, upperHouse.Point) > maxNeighbourMeters {
		return geo.Point{}, "", false
	}
	fraction := float64(registerNumber.Value-lowerHouse.NumberValue) / float64(upperHouse.NumberValue-lowerHouse.NumberValue)
	return geo.Lerp(lowerHouse.Point, upperHouse.Point, fraction), fmt.Sprintf("nr. %d between nr. %s and nr. %s", registerNumber.Value, lowerHouse.NumberKey, upperHouse.NumberKey), true
}

// nearestSameSideHouse takes the closest house on the same side within maxNumberGap
// numbers; gap 0 is the same number with another suffix (12 for 12A).
func nearestSameSideHouse(sortedHouses []places.House, registerNumber address.Number, maxNumberGap int) (geo.Point, string, bool) {
	if registerNumber.Value == 0 {
		return geo.Point{}, "", false
	}
	var closestHouse *places.House
	closestGap := maxNumberGap + 1
	for i := range sortedHouses {
		house := &sortedHouses[i]
		numberGap := house.NumberValue - registerNumber.Value
		if numberGap < 0 {
			numberGap = -numberGap
		}
		if house.NumberValue%2 == registerNumber.Value%2 && numberGap < closestGap {
			closestHouse, closestGap = house, numberGap
		}
	}
	if closestHouse == nil {
		return geo.Point{}, "", false
	}
	return closestHouse.Point, fmt.Sprintf("nr. %s next to nr. %s", registerNumber.Key, closestHouse.NumberKey), true
}

func isNumberRange(numberKey string) bool { return strings.Contains(numberKey, "-") }

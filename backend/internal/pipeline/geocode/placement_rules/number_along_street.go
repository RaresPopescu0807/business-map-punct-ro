package placement_rules

import (
	"fmt"
	"slices"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
)

// placeNumberAlongStreet places a house number OSM does not have on its street: as far along
// the street's numbering line as the number is towards the highest number known on the
// street (PlacementQuery.HighestNumberOnStreet). The numbers grow the way the street's OSM
// houses say; when they do not say, from the end nearer the centre of the place, as Romanian
// streets are numbered. A kilometre on a road is a distance from that end: right where the
// road's kilometres start in the place, and past the street's end, where they start
// elsewhere.
func placeNumberAlongStreet(placementQuery *PlacementQuery) (geo.Point, string, bool) {
	registerNumber, kilometres := placementQuery.RegisterAddress.Number.Value, placementQuery.RegisterAddress.Number.Kilometres
	if placementQuery.MatchedStreet == nil || placementQuery.Settlement == nil || (registerNumber == 0 || placementQuery.HighestNumberOnStreet == 0) && kilometres == 0 {
		return geo.Point{}, "", false
	}
	street := placementQuery.MatchedStreet.Street
	numberingLine := street.NumberingLine
	if len(numberingLine) < 2 {
		return geo.Point{}, "", false
	}
	numberingDirection := street.NumberingDirection
	if centre := placementQuery.Settlement.Centre; numberingDirection == 0 && geo.DistanceMeters(numberingLine[len(numberingLine)-1], centre) < geo.DistanceMeters(numberingLine[0], centre) {
		numberingDirection = -1
	}
	if numberingDirection < 0 {
		numberingLine = slices.Clone(numberingLine)
		slices.Reverse(numberingLine)
	}
	lineMeters := geo.LengthMeters(numberingLine)
	if kilometres > 0 {
		if kilometres*1000 > lineMeters {
			return geo.Point{}, "", false
		}
		return geo.PointAlong(numberingLine, kilometres*1000),
			fmt.Sprintf("km %g along %s (%s)", kilometres, street.OSMName, placementQuery.MatchedStreet.HowMatched()), true
	}
	fraction := min(float64(registerNumber)/float64(placementQuery.HighestNumberOnStreet), 1)
	return geo.PointAlong(numberingLine, fraction*lineMeters),
		fmt.Sprintf("nr. %d of %d along %s (%s)", registerNumber, placementQuery.HighestNumberOnStreet, street.OSMName, placementQuery.MatchedStreet.HowMatched()), true
}

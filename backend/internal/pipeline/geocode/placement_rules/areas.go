package placement_rules

import (
	"fmt"
	"slices"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
)

// The area and centre rules place the address by the place it names.

// placeAtAreaBlock places the company at its block, in the area the register names: "Cart.
// DOROBANŢI 2, Bl. F24" at block F24 of Dorobanți 2 in Buzău. Block names repeat across a
// town's neighbourhoods, so only a block within maxBlockToAreaMeters of the area counts.
func placeAtAreaBlock(placementQuery *PlacementQuery) (geo.Point, string, bool) {
	areaKey, ok := registerAreaKey(placementQuery)
	if !ok || placementQuery.RegisterAddress.BlockKey == "" {
		return geo.Point{}, "", false
	}
	areaPoints := placementQuery.UAT.AreasNamed(areaKey)
	var blocksNearArea []geo.Point
	for _, blockPoint := range placementQuery.UAT.BlocksNamed(placementQuery.RegisterAddress.BlockKey) {
		if slices.ContainsFunc(areaPoints, func(areaPoint geo.Point) bool {
			return geo.DistanceMeters(areaPoint, blockPoint) <= maxBlockToAreaMeters
		}) {
			blocksNearArea = append(blocksNearArea, blockPoint)
		}
	}
	blockCentre, ok := samePlace(blocksNearArea)
	return blockCentre, fmt.Sprintf("block %s in area %s", strings.ToUpper(placementQuery.RegisterAddress.BlockKey), areaKey), ok
}

func placeAtNamedArea(placementQuery *PlacementQuery) (geo.Point, string, bool) {
	areaKey, ok := registerAreaKey(placementQuery)
	if !ok {
		return geo.Point{}, "", false
	}
	return areaCentre(placementQuery, placementQuery.UAT.AreasNamed(areaKey), "area "+areaKey)
}

// registerAreaKey returns the area the register names as the street: as an area ("Cart.
// Dorobanți 2"), or as a street OSM has no street of ("Str. Pipera" where Pipera is a
// district). When streets of that name exist but none could be chosen, the area would be a
// guess.
func registerAreaKey(placementQuery *PlacementQuery) (string, bool) {
	switch {
	case placementQuery.RegisterAddress.Street.NameKey == "":
		return "", false // a designation without a name ("Platforma nr. 1")
	case placementQuery.RegisterAddress.Street.Kind == address.NamedArea:
	case placementQuery.RegisterAddress.Street.Kind == address.NamedStreet && !placementQuery.StreetNameFound:
	default:
		return "", false
	}
	return placementQuery.RegisterAddress.Street.NameKey, true
}

// placeAtLocalityArea places the company at the centre of the suburb, quarter or zone the register
// names as its locality ("Loc. Danc, Com. Holboca"), when OSM maps it only as a named area,
// not as a settlement.
func placeAtLocalityArea(placementQuery *PlacementQuery) (geo.Point, string, bool) {
	settlementKey := placementQuery.RegisterAddress.SettlementKey()
	if placementQuery.Settlement != nil || settlementKey == "" {
		return geo.Point{}, "", false
	}
	return areaCentre(placementQuery, placementQuery.UAT.AreasNamed(settlementKey), "area "+settlementKey+" (the register's locality)")
}

// areaCentre is a point around the centre of a named area's points (see scatter), unless
// they lie too far apart to be one area.
func areaCentre(placementQuery *PlacementQuery, areaPoints []geo.Point, detail string) (geo.Point, string, bool) {
	if len(areaPoints) == 0 || geo.MaxSpreadMeters(areaPoints) > maxSameAreaMeters {
		return geo.Point{}, "", false
	}
	centre, _ := geo.Centroid(areaPoints)
	return scatter(placementQuery, centre, nil), detail, true
}

func placeAtVillageCentre(placementQuery *PlacementQuery) (geo.Point, string, bool) {
	if placementQuery.Settlement == nil || placementQuery.ImpliedSettlement || !placementQuery.Settlement.IsVillage() {
		return geo.Point{}, "", false
	}
	return scatter(placementQuery, placementQuery.Settlement.Centre, placementQuery.Settlement), "centre of " + placementQuery.Settlement.OSMName, true
}

// placeAtLocalityCentre is the best guess left: the centre of the place the register names
// (a town, a town quarter, a Bucharest sector) or, when it names none OSM has, of the UAT's
// seat, the settlement named like it. In a city that is kilometres from the company.
func placeAtLocalityCentre(placementQuery *PlacementQuery) (geo.Point, string, bool) {
	place, detail := placementQuery.Settlement, ""
	if place == nil {
		place, detail = placementQuery.UAT.Settlement(placementQuery.UAT.NameKey), ", the seat of "+placementQuery.UAT.NameKey
	}
	if place == nil {
		return geo.Point{}, "", false
	}
	return scatter(placementQuery, place.Centre, place), "centre of " + place.OSMName + detail, true
}

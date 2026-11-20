package geocode

import (
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode/placement_rules"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// placeOf is the place the register's address was resolved to (placementQuery nil when its
// locality was not found), in county as the register writes it. A company placed from
// ANAF's address keeps the place of the register's, which is in the same UAT.
func placeOf(county string, placementQuery *placement_rules.PlacementQuery) repository.Place {
	place := repository.Place{County: county}
	if placementQuery == nil {
		return place
	}
	uat := placementQuery.UAT
	place.UAT, place.UATKind = uat.OSMName(), int16(uat.Kind)
	if centre, ok := uat.Centre(); ok {
		place.UATLat, place.UATLon = microDegrees(centre.Lat), microDegrees(centre.Lon)
	}
	if settlement := placementQuery.Settlement; settlement != nil {
		place.Settlement = settlement.OSMName
		place.Lat, place.Lon = microDegrees(settlement.Centre.Lat), microDegrees(settlement.Centre.Lon)
	}
	return place
}

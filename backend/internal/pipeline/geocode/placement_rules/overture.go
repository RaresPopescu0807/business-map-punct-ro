package placement_rules

import (
	"fmt"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
)

// placeAtOverturePlace places the address at the Overture place of the company's name in
// its UAT whose address names its street: a business's shop often lies far from its
// registered seat, on another street. House numbers are not compared.
func placeAtOverturePlace(placementQuery *PlacementQuery) (geo.Point, string, bool) {
	registerAddress := placementQuery.RegisterAddress
	if registerAddress.Street.Kind != address.NamedStreet && len(registerAddress.StreetParts) == 0 {
		return geo.Point{}, "", false
	}
	streetOnly := registerAddress
	streetOnly.Number = address.Number{}
	var points []geo.Point
	var detail string
	for _, place := range placementQuery.OverturePlaces {
		if place.Street.Kind != address.NamedStreet || !placementQuery.UAT.Contains(place.Point) {
			continue
		}
		// The place's street, read in the register address's locality.
		placeAddress := address.Address{Locality: registerAddress.Locality, Street: place.Street}
		if address.SamePlace(streetOnly, placeAddress) {
			points = append(points, place.Point)
			detail = fmt.Sprintf("%s, %s", place.Name, place.Address)
		}
	}
	point, ok := samePlace(points)
	return point, detail, ok
}

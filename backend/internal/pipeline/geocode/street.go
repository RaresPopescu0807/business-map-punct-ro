package geocode

import (
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode/placement_rules"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode/street_match"
)

// matchStreet looks up the OSM street of the address (see street_match.FindStreet).
func matchStreet(placementQuery *placement_rules.PlacementQuery) (*street_match.MatchedStreet, bool) {
	return street_match.FindStreet(&street_match.StreetQuery{
		RegisterAddress: placementQuery.RegisterAddress, UAT: placementQuery.UAT, Settlement: placementQuery.Settlement, ImpliedSettlement: placementQuery.ImpliedSettlement,
		FoundOnStreet: func(matchedStreet *street_match.MatchedStreet) bool {
			return placement_rules.FoundOnStreet(placementQuery, matchedStreet)
		},
	})
}

// villageAfterStreet reads a street written with one of the town's villages after it as
// that street of that village (BRANULUI TOHANUL NOU, "Oraş Zărneşti": Strada Branului in
// Tohanu Nou), when the register names only the town and no street has the whole name. It
// reports whether the street names a village; the village stands even when the street is
// not found in it.
func (resolver *resolver) villageAfterStreet(placementQuery *placement_rules.PlacementQuery) bool {
	if !placementQuery.ImpliedSettlement {
		return false
	}
	village, streetTokens := placementQuery.UAT.SettlementEnding(placementQuery.RegisterAddress.Street.NameWords)
	if village == nil || village == placementQuery.Settlement {
		return false
	}
	resolver.settleIn(placementQuery, village)
	placementQuery.ImpliedSettlement = false
	placementQuery.RegisterAddress.Street.NameWords, placementQuery.RegisterAddress.Street.NameKey, placementQuery.RegisterAddress.Street.UnnotedKey = streetTokens, strings.Join(streetTokens, " "), ""
	placementQuery.MatchedStreet, placementQuery.StreetNameFound = matchStreet(placementQuery)
	return true
}

// streetAsVillage takes a street named like one of the town's villages, and no street, for
// that village ("Municipiul Bistrița", UNIREA for the village Unirea), when the register
// names only the town. It reports whether it did.
func (resolver *resolver) streetAsVillage(placementQuery *placement_rules.PlacementQuery) bool {
	if !placementQuery.ImpliedSettlement {
		return false
	}
	settlement := placementQuery.UAT.Settlement(placementQuery.RegisterAddress.Street.NameKey)
	if settlement == nil || settlement == placementQuery.Settlement {
		return false
	}
	resolver.settleIn(placementQuery, settlement)
	placementQuery.ImpliedSettlement = false
	return true
}

// matchStreetPart tries the parts of a street field that holds more than a street, when the
// whole field names none (see address.Address.StreetParts): the first part that is a street
// of the UAT stands for the field, or else the first that is an area OSM maps there.
func matchStreetPart(placementQuery *placement_rules.PlacementQuery) {
	var areaPart *address.Street
	for _, part := range placementQuery.RegisterAddress.StreetParts {
		partQuery := *placementQuery
		partQuery.RegisterAddress.Street = part
		switch part.Kind {
		case address.NamedStreet:
			if matchedStreet, _ := matchStreet(&partQuery); matchedStreet != nil {
				placementQuery.RegisterAddress.Street, placementQuery.MatchedStreet = part, matchedStreet
				return
			}
		case address.NamedArea:
			if areaPart == nil && len(placementQuery.UAT.AreasNamed(part.NameKey)) > 0 {
				areaPart = &part
			}
		}
	}
	if areaPart != nil {
		placementQuery.RegisterAddress.Street = *areaPart
	}
}

package geocode

import (
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode/placement_rules"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/overture"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/places"
)

type resolver struct {
	index          *places.Index
	overturePlaces overture.Places // of the "overture" rule, for the companies' register addresses
}

func newResolver(index *places.Index) *resolver {
	return &resolver{index: index}
}

// resolve places one address alone (see resolveAddresses).
func (resolver *resolver) resolve(registerAddress address.Address) placement_rules.Placement {
	return resolver.resolveAddresses([]address.Address{registerAddress}, nil)[0]
}

// query ties an address to its locality (locality.go), then to its street (street.go); nil,
// with the reason, when its locality is not found.
func (resolver *resolver) query(registerAddress address.Address) (*placement_rules.PlacementQuery, string) {
	uat, settlement, unresolvedReason := resolver.findLocality(registerAddress)
	if uat == nil && registerAddress.Street.Kind == address.NamedStreet {
		// A guess: the one UAT of the county with a street of that name.
		if uats := resolver.index.UATsWithStreet(registerAddress.Locality.CountyKey, registerAddress.Street.NameKey); len(uats) == 1 {
			uat = uats[0]
		}
	}
	if uat == nil {
		return nil, unresolvedReason
	}
	placementQuery := &placement_rules.PlacementQuery{RegisterAddress: registerAddress, UAT: uat, ImpliedSettlement: registerAddress.SettlementKey() == ""}
	resolver.settleIn(placementQuery, settlement)
	if registerAddress.Street.Kind == address.NamedStreet {
		placementQuery.MatchedStreet, placementQuery.StreetNameFound = matchStreet(placementQuery)
		if placementQuery.MatchedStreet == nil && !placementQuery.StreetNameFound && !resolver.villageAfterStreet(placementQuery) {
			resolver.streetAsVillage(placementQuery)
		}
	}
	if placementQuery.MatchedStreet == nil && !placementQuery.StreetNameFound {
		matchStreetPart(placementQuery)
	}
	return placementQuery, ""
}

package geocode

import (
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode/placement_rules"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/places"
)

// settleIn takes settlement, nil for none, as the settlement the address is in.
func (resolver *resolver) settleIn(placementQuery *placement_rules.PlacementQuery, settlement *places.Settlement) {
	placementQuery.Settlement = settlement
}

// findLocality finds the UAT the register names and, when it names one, the settlement or
// Bucharest sector inside it.
func (resolver *resolver) findLocality(registerAddress address.Address) (*places.UAT, *places.Settlement, string) {
	registerLocality := registerAddress.Locality
	settlementKey := registerAddress.SettlementKey()

	var uat *places.UAT
	var unresolvedReason string
	switch {
	case registerLocality.UATKey != "":
		uat, unresolvedReason = resolver.findUAT(registerLocality.CountyKey, registerLocality.UATKey, registerLocality.UATKind, settlementKey)
		unresolvedReason = "uat_" + unresolvedReason
	case settlementKey != "":
		// A single name: a town or commune, else a village that is unique in the county.
		uat, unresolvedReason = resolver.findUAT(registerLocality.CountyKey, settlementKey, address.UnknownKind, "")
		unresolvedReason = "locality_" + unresolvedReason
	default:
		return nil, nil, "locality_missing"
	}
	switch {
	case uat == nil:
		return nil, nil, unresolvedReason
	case settlementKey != "":
		return uat, uat.Settlement(settlementKey), ""
	case registerLocality.UATKind == address.Comuna:
		return uat, nil, "" // "Comuna X": which village is not said
	default:
		return uat, uat.Settlement(uat.NameKey), "" // "Municipiul X": the town itself
	}
}

// findUAT looks a UAT up by name. Same-named UATs of a county are told apart by kind,
// then by which one has the settlement. When OSM names the UAT differently (after its
// seat village, "Porumbenii Mari" for Porumbeni, or with another spelling), the UAT is
// found through a village with that name that is unique in the county.
func (resolver *resolver) findUAT(countyKey, uatKey string, uatKind address.UATKind, settlementKey string) (*places.UAT, string) {
	uats := resolver.index.UATsNamed(countyKey, uatKey)
	if len(uats) > 1 {
		uats = narrowUATs(uats, func(uat *places.UAT) bool { return uat.Kind == uatKind })
	}
	if len(uats) > 1 && settlementKey != "" {
		uats = narrowUATs(uats, func(uat *places.UAT) bool { return uat.Settlement(settlementKey) != nil })
	}
	// OSM may name a commune after one of the villages of its name: the county's UAT with a
	// village named by each word is it (Florești-Stoenești, named Stoenești in OSM, has
	// Florești and Stoenești).
	// TODO: Florești-Stoenești (Giurgiu) is the only commune this finds; once its boundary is
	// named so in OSM, drop this. Its namesake Comuna Stoenești stays ambiguous until then.
	if uatWords := strings.Fields(uatKey); len(uats) == 0 && len(uatWords) > 1 {
		uats = resolver.index.UATsWithSettlements(countyKey, uatWords)
	}
	switch {
	case len(uats) == 1:
		return uats[0], ""
	case len(uats) > 1:
		return nil, "ambiguous"
	}
	unresolvedReason := "not_found"
	for _, villageKey := range []string{settlementKey, uatKey} {
		if villageKey == "" {
			continue
		}
		switch namedSettlements := resolver.index.SettlementsNamed(countyKey, villageKey); {
		case len(namedSettlements) == 1:
			return namedSettlements[0].UAT, ""
		case len(namedSettlements) > 1:
			unresolvedReason = "ambiguous"
		}
	}
	return nil, unresolvedReason
}

// narrowUATs keeps the UATs that satisfy keep, unless none does.
func narrowUATs(uats []*places.UAT, keep func(*places.UAT) bool) []*places.UAT {
	var keptUATs []*places.UAT
	for _, uat := range uats {
		if keep(uat) {
			keptUATs = append(keptUATs, uat)
		}
	}
	if len(keptUATs) == 0 {
		return uats
	}
	return keptUATs
}

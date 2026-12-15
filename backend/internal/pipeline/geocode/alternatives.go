package geocode

import (
	"fmt"
	"slices"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode/placement_rules"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/sources/tax_payers"
)

// Source is the address a company was placed by.
type Source int8

const (
	Register Source = iota
	ANAFSeat
	FiscalDomicile
)

func (source Source) String() string {
	return []string{"register", "anaf_seat", "fiscal_domicile"}[source]
}

func improvable(precision placement_rules.Precision) bool {
	return precision == placement_rules.AreaLevel || precision == placement_rules.LocalityOnly || precision == placement_rules.Unresolved
}

func moreExact(precision, than placement_rules.Precision) bool {
	return precision != placement_rules.Unresolved && (than == placement_rules.Unresolved || precision < than)
}

// placeAlternatives places ANAF's addresses of the companies placed badly, the seat first,
// and takes one only when it is more exact and in the same UAT as the register's address (or
// its county, when that has no UAT): the place filters use the register's names.
func (resolver *resolver) placeAlternatives(registerAddresses []address.Address, registerQueries []*placement_rules.PlacementQuery,
	placements []placement_rules.Placement, sources []Source, anafAddresses []tax_payers.Addresses, scatterSeeds []uint64) alternativeMoves {
	type candidate struct {
		company int
		source  Source
	}
	var candidates []candidate
	var candidateAddresses []address.Address
	var candidateSeeds []uint64
	addCandidate := func(company int, source Source, alternative *address.Address) {
		if alternative != nil {
			candidates = append(candidates, candidate{company, source})
			candidateAddresses = append(candidateAddresses, *alternative)
			candidateSeeds = append(candidateSeeds, scatterSeeds[company])
		}
	}
	for i, companyAddresses := range anafAddresses {
		if improvable(placements[i].Precision) {
			addCandidate(i, ANAFSeat, companyAddresses.Seat)
			addCandidate(i, FiscalDomicile, companyAddresses.FiscalDomicile)
		}
	}
	candidateQueries, unresolvedReasons := resolver.buildQueries(candidateAddresses)
	highestNumbers := highestNumbersOnStreets(slices.Concat(registerQueries, candidateQueries))
	candidatePlacements := resolver.placeQueries(candidateQueries, unresolvedReasons, candidateSeeds, highestNumbers)

	registerPrecisions := map[int]placement_rules.Precision{}
	for j, candidate := range candidates {
		i, candidatePlacement := candidate.company, candidatePlacements[j]
		if !moreExact(candidatePlacement.Precision, placements[i].Precision) ||
			!sameUnit(registerAddresses[i], registerQueries[i], candidateQueries[j]) {
			continue
		}
		if _, moved := registerPrecisions[i]; !moved {
			registerPrecisions[i] = placements[i].Precision
		}
		candidatePlacement.RuleName = candidate.source.String() + "." + candidatePlacement.RuleName
		placements[i], sources[i] = candidatePlacement, candidate.source
	}
	moves := alternativeMoves{}
	for i, registerPrecision := range registerPrecisions {
		moves[move{sources[i], registerPrecision, placements[i].Precision}]++
	}
	return moves
}

func sameUnit(registerAddress address.Address, registerQuery, alternativeQuery *placement_rules.PlacementQuery) bool {
	switch {
	case alternativeQuery == nil:
		return false
	case registerQuery != nil:
		return alternativeQuery.UAT == registerQuery.UAT
	}
	countyKey := registerAddress.Locality.CountyKey
	return countyKey != "" && alternativeQuery.RegisterAddress.Locality.CountyKey == countyKey
}

type move struct {
	source   Source
	from, to placement_rules.Precision
}

// alternativeMoves counts the companies an alternative placed better.
type alternativeMoves map[move]int

func (moves alternativeMoves) printSummary() {
	if len(moves) == 0 {
		fmt.Println("    no company placed better by ANAF's addresses")
		return
	}
	fmt.Println("    placed better by ANAF's addresses:")
	for _, source := range []Source{ANAFSeat, FiscalDomicile} {
		for _, from := range []placement_rules.Precision{placement_rules.Unresolved, placement_rules.LocalityOnly, placement_rules.AreaLevel} {
			for to := placement_rules.Overture; to <= placement_rules.LocalityOnly; to++ {
				if count := moves[move{source, from, to}]; count > 0 {
					fmt.Printf("      %-16s %-10s -> %-12s %8d\n", source, from, to, count)
				}
			}
		}
	}
}

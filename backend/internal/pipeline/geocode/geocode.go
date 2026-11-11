// Package geocode places companies on the map from their register address, on the map of
// the places package.
//
// Every address is resolved in three steps (resolver.go):
//
//  1. locality.go ties it to its administrative unit (commune, town, city or Bucharest)
//     and, when the register says, to its village or sector;
//  2. street.go finds its street among the OSM streets of that unit (street_match/);
//  3. placement_rules/ places it by the first rule of its ladder that can, from the exact
//     building down to the centre of the locality.
//
// Each placement records which rule produced it, and its precision is stored next to the
// coordinates so that approximate placements can be told apart from exact ones. report.go
// prints how the companies were placed and writes the per-company report.
package geocode

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode/placement_rules"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/places"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// Locate places the companies on the map: it sets each one's Lat, Lon and Precision, prints
// how they were placed, and writes the report to reportPath unless it is "".
func Locate(index *places.Index, companies []repository.Company, reportPath string) error {
	resolver := newResolver(index)
	outcomes := resolveCompanies(resolver, companies)
	outcomes.printSummary()
	if reportPath != "" {
		if err := outcomes.writeCSV(reportPath); err != nil {
			return err
		}
		fmt.Printf("    report written to %s\n", reportPath)
	}
	return nil
}

// resolveCompanies places every company, setting its Lat, Lon and Precision.
func resolveCompanies(resolver *resolver, companies []repository.Company) outcomes {
	addresses := make([]address.Address, len(companies))
	for i, company := range companies {
		addresses[i] = address.Parse(company.County, company.Locality, company.Street, company.StreetNumber, company.Block, int(company.Sector))
		addresses[i].Postcode = address.ParsePostcode(company.PostalCode)
	}
	scatterSeeds := make([]uint64, len(companies))
	for i, company := range companies {
		scatterSeeds[i] = uint64(company.CUI)
	}
	placements := resolver.resolveAddresses(addresses, scatterSeeds)
	companyOutcomes := make(outcomes, len(companies))
	for i := range companies {
		company, placement := &companies[i], placements[i]
		company.GeocodePrecision = int16(placement.Precision)
		company.Lat, company.Lon = 0, 0
		if placement.Precision != placement_rules.Unresolved {
			company.Lat, company.Lon = microDegrees(placement.Point.Lat), microDegrees(placement.Point.Lon)
		}
		companyOutcomes[i] = outcome{company: company, placement: placement}
	}
	return companyOutcomes
}

// microDegrees converts degrees to the integer micro-degrees stored in the database (~11 cm).
func microDegrees(degrees float64) int32 {
	return int32(math.Round(degrees * 1e6))
}

// resolveAddresses resolves the addresses in parallel, in two passes: it ties each address
// to its locality and street (resolver.go), then places it, once the highest house number
// the register and OSM give on each street is known (see highestNumbersOnStreets).
// scatterSeeds give each address its PlacementQuery.ScatterSeed; nil gives them all 0.
func (resolver *resolver) resolveAddresses(addresses []address.Address, scatterSeeds []uint64) []placement_rules.Placement {
	placementQueries := make([]*placement_rules.PlacementQuery, len(addresses))
	unresolvedReasons := make([]string, len(addresses))
	inParallel(len(addresses), func(i int) {
		placementQueries[i], unresolvedReasons[i] = resolver.query(addresses[i])
	})
	highestNumbers := highestNumbersOnStreets(placementQueries)
	placements := make([]placement_rules.Placement, len(addresses))
	inParallel(len(addresses), func(i int) {
		if placementQueries[i] == nil {
			placements[i] = placement_rules.Placement{RuleName: "unresolved." + unresolvedReasons[i]}
			return
		}
		if scatterSeeds != nil {
			placementQueries[i].ScatterSeed = scatterSeeds[i]
		}
		if placementQueries[i].MatchedStreet != nil {
			placementQueries[i].HighestNumberOnStreet = highestNumbers[placementQueries[i].MatchedStreet.Street]
		}
		placements[i] = placement_rules.Place(placementQueries[i])
	})
	return placements
}

// highestNumbersOnStreets returns, for each street an address was matched to, the highest
// house number OSM has on it, or the register's numbers on it reach: their 95th percentile,
// so that a number that is no house number ("GARAJ NR. 1529") does not stretch the street.
func highestNumbersOnStreets(placementQueries []*placement_rules.PlacementQuery) map[*places.Street]int {
	registerNumbers := map[*places.Street][]int{}
	for _, placementQuery := range placementQueries {
		if placementQuery != nil && placementQuery.MatchedStreet != nil && placementQuery.RegisterAddress.Number.Value > 0 {
			street := placementQuery.MatchedStreet.Street
			registerNumbers[street] = append(registerNumbers[street], placementQuery.RegisterAddress.Number.Value)
		}
	}
	highestNumbers := make(map[*places.Street]int, len(registerNumbers))
	for street, numbers := range registerNumbers {
		slices.Sort(numbers)
		highestNumber := numbers[len(numbers)*95/100]
		if sortedHouses := street.Houses.Sorted(); len(sortedHouses) > 0 {
			highestNumber = max(highestNumber, sortedHouses[len(sortedHouses)-1].NumberValue)
		}
		highestNumbers[street] = highestNumber
	}
	return highestNumbers
}

// inParallel calls work for 0 to count-1, split among the CPUs.
func inParallel(count int, work func(i int)) {
	workers := runtime.GOMAXPROCS(0)
	chunkSize := (count + workers - 1) / workers
	var wg sync.WaitGroup
	for chunkStart := 0; chunkStart < count; chunkStart += chunkSize {
		wg.Go(func() {
			for i := chunkStart; i < min(chunkStart+chunkSize, count); i++ {
				work(i)
			}
		})
	}
	wg.Wait()
}

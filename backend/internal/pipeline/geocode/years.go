package geocode

import (
	"fmt"
	"maps"
	"slices"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode/placement_rules"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/places"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// LocateYears places the companies in their past years, once the companies are placed. A
// year's address that is the same place as the company's today (address.SamePlace) takes
// the company's point and place, so that a company that did not move stays put from
// year to year, however differently the year's dump of the register wrote its address.
// Any other is placed like a company's, and only it keeps the year's FullAddress.
func LocateYears(index *places.Index, companies []repository.Company, pastYears []repository.CompanyYear) {
	companyIndex := make(map[int32]int, len(companies))
	for i, company := range companies {
		companyIndex[company.CUI] = i
	}
	samePlace := make([]bool, len(pastYears))
	inParallel(len(pastYears), func(i int) {
		company := &companies[companyIndex[pastYears[i].CUI]]
		samePlace[i] = address.SamePlace(yearAddress(&pastYears[i]),
			parseAddress(company.County, company.Locality, company.Street, company.StreetNumber, company.Block, company.PostalCode, company.Sector))
	})

	var moved []int
	movedByYear := map[int16]int{}
	for i := range pastYears {
		pastYear, company := &pastYears[i], &companies[companyIndex[pastYears[i].CUI]]
		if samePlace[i] {
			pastYear.County, pastYear.Locality, pastYear.Sector = company.County, company.Locality, company.Sector
			pastYear.Lat, pastYear.Lon, pastYear.Place = company.Lat, company.Lon, company.Place
			pastYear.FullAddress = ""
		} else {
			moved = append(moved, i)
			movedByYear[pastYear.Year]++
			if pastYear.FullAddress == company.FullAddress {
				pastYear.FullAddress = ""
			}
		}
	}
	movedAddresses := make([]address.Address, len(moved))
	scatterSeeds := make([]uint64, len(moved))
	for j, i := range moved {
		movedAddresses[j], scatterSeeds[j] = yearAddress(&pastYears[i]), uint64(pastYears[i].CUI)
	}
	resolver := newResolver(index)
	placementQueries, unresolvedReasons := resolver.buildQueries(movedAddresses)
	placements := resolver.placeQueries(placementQueries, unresolvedReasons, scatterSeeds, highestNumbersOnStreets(placementQueries))
	countByPrecision := map[placement_rules.Precision]int{}
	for j, i := range moved {
		countByPrecision[placements[j].Precision]++
		pastYears[i].Place = placeOf(pastYears[i].County, placementQueries[j])
		pastYears[i].Lat, pastYears[i].Lon = 0, 0
		if placements[j].Precision != placement_rules.Unresolved {
			pastYears[i].Lat, pastYears[i].Lon = microDegrees(placements[j].Point.Lat), microDegrees(placements[j].Point.Lon)
		}
	}

	fmt.Printf("    past years: %d company years at the company's place today, %d placed from the year's address\n",
		len(pastYears)-len(moved), len(moved))
	for _, year := range slices.Sorted(maps.Keys(movedByYear)) {
		fmt.Printf("      %d: %d at another place\n", year, movedByYear[year])
	}
	for precision := placement_rules.Overture; precision <= placement_rules.LocalityOnly; precision++ {
		fmt.Printf("      %-12s %8d\n", precision, countByPrecision[precision])
	}
	fmt.Printf("      %-12s %8d\n", placement_rules.Unresolved, countByPrecision[placement_rules.Unresolved])
}

func yearAddress(pastYear *repository.CompanyYear) address.Address {
	return parseAddress(pastYear.County, pastYear.Locality, pastYear.Street, pastYear.StreetNumber, pastYear.Block, pastYear.PostalCode, pastYear.Sector)
}

// parseAddress parses a register address for the resolver.
func parseAddress(county, locality, street, streetNumber, block, postalCode string, sector int16) address.Address {
	parsed := address.Parse(county, locality, street, streetNumber, block, int(sector))
	parsed.Postcode = address.ParsePostcode(postalCode)
	return parsed
}

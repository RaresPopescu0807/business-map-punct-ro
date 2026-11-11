package placement_rules

import (
	"fmt"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode/street_match"
)

// The street rules place the address by its street itself.

func placeAtStreetBlock(placementQuery *PlacementQuery) (geo.Point, string, bool) {
	if placementQuery.MatchedStreet == nil || placementQuery.RegisterAddress.BlockKey == "" {
		return geo.Point{}, "", false
	}
	streetLines := placementQuery.MatchedStreet.Section.Lines
	if len(streetLines) == 0 {
		return geo.Point{}, "", false
	}
	nearStreet := func(blockPoints []geo.Point) []geo.Point {
		var blocksNearStreet []geo.Point
		for _, blockPoint := range blockPoints {
			if _, metersToStreet, _ := geo.NearestOnLines(blockPoint, streetLines); metersToStreet <= street_match.MaxBlockToStreetMeters {
				blocksNearStreet = append(blocksNearStreet, blockPoint)
			}
		}
		return blocksNearStreet
	}
	// Block names repeat across a town. Of the blocks near the street, those OSM tags with it
	// win (B7 of Bulevardul Unirii, not of a side street); then those it tags with no street;
	// those it tags with another street only when there are no others.
	var blocksNearStreet []geo.Point
	for _, blockPoints := range [][]geo.Point{
		placementQuery.UAT.BlocksNamedOn(placementQuery.RegisterAddress.BlockKey, placementQuery.MatchedStreet.Street.NameKey),
		placementQuery.UAT.BlocksNamedUntagged(placementQuery.RegisterAddress.BlockKey),
		placementQuery.UAT.BlocksNamed(placementQuery.RegisterAddress.BlockKey),
	} {
		if blocksNearStreet = nearStreet(blockPoints); len(blocksNearStreet) > 0 {
			break
		}
	}
	blockCentre, ok := samePlace(blocksNearStreet)
	return blockCentre, fmt.Sprintf("block %s on %s", strings.ToUpper(placementQuery.RegisterAddress.BlockKey), placementQuery.MatchedStreet.Street.OSMName), ok
}

func placeAtStreetAnchor(placementQuery *PlacementQuery) (geo.Point, string, bool) {
	if placementQuery.MatchedStreet == nil {
		return geo.Point{}, "", false
	}
	// The stretch inside the company's settlement or sector represents the street there.
	anchorSection := placementQuery.MatchedStreet.Section
	if settlementSection := placementQuery.MatchedStreet.Street.In(placementQuery.Settlement); placementQuery.Settlement != nil && settlementSection != nil {
		anchorSection = settlementSection
	}
	return anchorSection.Anchor, fmt.Sprintf("%s, house not found (%s)", placementQuery.MatchedStreet.Street.OSMName, placementQuery.MatchedStreet.HowMatched()), true
}

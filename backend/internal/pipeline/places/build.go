package places

import (
	"maps"
	"slices"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/sources/osm"
)

// indexBuilder files an extract's features into a new Index. It holds what only the filing
// needs: where each UAT and settlement outline lies, to tell which one a feature is in,
// and the streetPieces of each street until they are joined into streets.
type indexBuilder struct {
	*Index
	uatRegions          *geo.RegionIndex
	uatOfPolygon        []*UAT // per polygon of uatRegions
	outlineRegions      *geo.RegionIndex
	settlementOfOutline []*Settlement                   // per polygon of outlineRegions
	streetPieces        map[*UAT]multimap[*streetPiece] // by name key
}

func build(extract *osm.Extract) *indexBuilder {
	builder := &indexBuilder{Index: &Index{}, streetPieces: map[*UAT]multimap[*streetPiece]{}}
	builder.addBoundaries(extract.Boundaries)
	builder.addSettlements(extract.Places)
	builder.addOutlines(extract.Outlines)
	for _, osmAddress := range extract.Addresses {
		builder.addAddress(osmAddress)
	}
	for _, osmStreet := range extract.Streets {
		builder.addStreet(osmStreet)
	}
	for _, osmArea := range extract.Areas {
		builder.addArea(osmArea)
	}
	for _, osmBlock := range extract.Blocks {
		builder.addBlock(osmBlock)
	}
	builder.finish()
	return builder
}

// uatAt returns the UAT containing point, nil outside Romania.
func (builder *indexBuilder) uatAt(point geo.Point) *UAT {
	if boundaryIndex := builder.uatRegions.Locate(point); boundaryIndex >= 0 {
		return builder.uatOfPolygon[boundaryIndex]
	}
	return nil
}

// regionCellDegrees is the grid cell of the indexes of UATs and settlement outlines: about
// a kilometre, much smaller than a commune.
const regionCellDegrees = 0.01

func (builder *indexBuilder) addBoundaries(boundaries []osm.Boundary) {
	var polygons []*geo.Polygon
	for _, boundary := range boundaries {
		uat := builder.newUAT(address.NormalizeName(boundary.CountyName), boundary.Name, boundary.UATKind)
		polygon := geo.NewPolygon(boundary.Rings)
		uat.boundary = append(uat.boundary, polygon)
		polygons = append(polygons, polygon)
		builder.uatOfPolygon = append(builder.uatOfPolygon, uat)
	}
	builder.uatRegions = geo.NewRegionIndex(polygons, regionCellDegrees)
}

func (builder *indexBuilder) newUAT(countyKey, osmName string, uatKind address.UATKind) *UAT {
	uat := &UAT{NameKey: address.NormalizeName(osmName), Kind: uatKind, countyKey: countyKey, osmName: osmName, settlementsByKey: map[string]*Settlement{}}
	builder.uats = append(builder.uats, uat)
	builder.uatsByName.add(countyKey, uat.NameKey, uat)
	return uat
}

func (builder *indexBuilder) addSettlements(osmPlaces []osm.Place) {
	for _, osmPlace := range osmPlaces {
		if uat := builder.uatAt(osmPlace.Point); uat != nil {
			if _, known := uat.settlementsByKey[address.NormalizeName(osmPlace.Name)]; !known {
				builder.newSettlement(uat, osmPlace.Name, osmPlace.Point).placeTag = osmPlace.PlaceTag
			}
		}
	}
}

// addOutlines gives settlements their outlines. An outline belongs to the settlement of
// the same name in the UAT that contains it; a settlement mapped only as an area (a
// Bucharest sector) is created here, centred on its outline. An outline that holds the
// centre of another settlement of its UAT is not the settlement's own area (OSM sometimes
// tags a whole commune as its seat village) and is dropped. A city or town named like its UAT is
// exempt: when it is divided into sectors, its centre lies inside one of them.
func (builder *indexBuilder) addOutlines(osmOutlines []osm.Outline) {
	var polygons []*geo.Polygon
	for _, osmOutline := range osmOutlines {
		var vertices []geo.Point
		for _, ring := range osmOutline.Rings {
			vertices = append(vertices, ring[:len(ring)-1]...) // the last vertex repeats the first
		}
		centre, _ := geo.Centroid(vertices)
		uat := builder.uatAt(centre)
		nameKey := address.NormalizeName(osmOutline.Name)
		if uat == nil || nameKey == "" {
			continue
		}
		polygon := geo.NewPolygon(osmOutline.Rings)
		if holdsAnotherSettlement(polygon, uat, nameKey) {
			continue
		}
		settlement, ok := uat.settlementsByKey[nameKey]
		if !ok {
			settlement = builder.newSettlement(uat, osmOutline.Name, centre)
		}
		settlement.outlines = append(settlement.outlines, polygon)
		polygons = append(polygons, polygon)
		builder.settlementOfOutline = append(builder.settlementOfOutline, settlement)
	}
	builder.outlineRegions = geo.NewRegionIndex(polygons, regionCellDegrees)
}

// holdsAnotherSettlement reports whether the outline of the settlement named settlementKey
// contains the place node of another settlement of uat, other than the city or town the UAT is
// named after. Settlements known only by an outline have no place node to hold.
func holdsAnotherSettlement(outline *geo.Polygon, uat *UAT, settlementKey string) bool {
	for _, otherSettlement := range uat.settlements {
		dividedCity := otherSettlement.NameKey == uat.NameKey && (otherSettlement.placeTag == "city" || otherSettlement.placeTag == "town")
		if otherSettlement.placeTag == "" || otherSettlement.NameKey == settlementKey || dividedCity {
			continue
		}
		if outline.Contains(otherSettlement.Centre) {
			return true
		}
	}
	return false
}

func (builder *indexBuilder) newSettlement(uat *UAT, osmName string, centre geo.Point) *Settlement {
	settlement := &Settlement{UAT: uat, OSMName: osmName, NameKey: address.NormalizeName(osmName), Centre: centre}
	uat.settlementsByKey[settlement.NameKey] = settlement
	uat.settlements = append(uat.settlements, settlement)
	builder.settlementsByName.add(uat.countyKey, settlement.NameKey, settlement)
	return settlement
}

// settlementAt returns the settlement of uat that a feature at point belongs to: the one whose
// outline contains point, else the one named by one of the feature's tags, else the nearest.
// Where the outlines of two settlements overlap, the outlines decide nothing.
func (builder *indexBuilder) settlementAt(uat *UAT, point geo.Point, taggedNames ...string) *Settlement {
	var outlinedAtPoint []*Settlement
	for _, outlineIndex := range builder.outlineRegions.LocateAll(point) {
		if settlement := builder.settlementOfOutline[outlineIndex]; settlement.UAT == uat && !slices.Contains(outlinedAtPoint, settlement) {
			outlinedAtPoint = append(outlinedAtPoint, settlement)
		}
	}
	if len(outlinedAtPoint) == 1 {
		return outlinedAtPoint[0]
	}
	for _, taggedName := range taggedNames {
		if settlement, ok := uat.settlementsByKey[address.NormalizeName(taggedName)]; ok {
			return settlement
		}
	}
	var nearest *Settlement
	nearestMeters := 0.0
	for _, settlement := range uat.settlements {
		if meters := geo.DistanceMeters(point, settlement.Centre); nearest == nil || meters < nearestMeters {
			nearest, nearestMeters = settlement, meters
		}
	}
	return nearest
}

func (builder *indexBuilder) addAddress(osmAddress osm.Address) {
	uat := builder.uatAt(osmAddress.Point)
	if uat == nil {
		return
	}
	parsedStreet := address.ParseStreet(osmAddress.StreetName)
	if parsedStreet.Kind == address.NamedArea && parsedStreet.NameKey != "" {
		uat.namedAreaAddresses.add(parsedStreet.NameKey, osmAddress.Point)
	}
	if osmAddress.HouseNumber == "" {
		return // an address without a number only tells where its area is
	}
	uat.addPostcode(osmAddress.Postcode, osmAddress.Point)
	// A block given as the house number: "Bl. E16", or just "F2", in a neighbourhood of
	// blocks.
	if blockKey := address.HouseNumberBlock(osmAddress.HouseNumber); blockKey != "" {
		uat.addBlock(blockKey, osmAddress.StreetName, osmAddress.Point)
	}
	houseNumber := address.ParseNumber(osmAddress.HouseNumber)
	if houseNumber.Key == "" {
		return
	}
	settlement := builder.settlementAt(uat, osmAddress.Point, osmAddress.PlaceName, osmAddress.CityName)
	if settlement == nil {
		return
	}
	switch {
	case parsedStreet.Kind == address.NamedStreet:
		streetPiece := builder.streetPieceFor(settlement, parsedStreet, osmAddress.StreetName)
		streetPiece.houses.add(houseNumber, osmAddress.Point)
	case osmAddress.StreetName == "":
		settlement.HousesWithoutStreet.add(houseNumber, osmAddress.Point)
	}
}

func (builder *indexBuilder) addStreet(osmStreet osm.StreetWay) {
	parsedStreet := address.ParseStreet(osmStreet.Name)
	if parsedStreet.Kind == address.NamedArea && parsedStreet.NameKey != "" && address.HasStreetType(osmStreet.Name) {
		// A street named after its quarter: "Strada Cartier 1 Mai" is a street called 1 Mai
		// (but "Parcul Industrial Hunedoara" is the road of an industrial park).
		parsedStreet.Kind = address.NamedStreet
	}
	if parsedStreet.Kind != address.NamedStreet {
		return
	}
	otherNameKeys := otherNameKeysOf(parsedStreet, osmStreet.OtherNames)
	for _, wayPart := range builder.splitWay(osmStreet.Points) {
		if wayPart.uat != nil && wayPart.settlement != nil && len(wayPart.points) >= 2 {
			streetPiece := builder.streetPieceFor(wayPart.settlement, parsedStreet, osmStreet.Name)
			streetPiece.lines = append(streetPiece.lines, wayPart.points)
			streetPiece.otherNameKeys = appendMissing(streetPiece.otherNameKeys, otherNameKeys...)
		}
	}
}

// otherNameKeysOf returns the name keys a street is also known by: its name without the
// note OSM adds to it ("Strada Martir Cornel Popescu (1918)"), and its other names (see
// osm.StreetWay.OtherNames).
func otherNameKeysOf(parsedStreet address.Street, osmOtherNames []string) []string {
	var otherNameKeys []string
	if parsedStreet.UnnotedKey != "" {
		otherNameKeys = append(otherNameKeys, parsedStreet.UnnotedKey)
	}
	for _, otherName := range osmOtherNames {
		if otherStreet := address.ParseStreet(otherName); otherStreet.Kind == address.NamedStreet && otherStreet.NameKey != parsedStreet.NameKey {
			otherNameKeys = append(otherNameKeys, otherStreet.NameKey)
		}
	}
	return otherNameKeys
}

// wayPart is a stretch of a way inside one UAT and settlement; both are nil for a stretch
// outside every UAT.
type wayPart struct {
	uat        *UAT
	settlement *Settlement
	points     []geo.Point
}

// splitWay splits a way where it crosses into another UAT or settlement. Each new part
// starts at the last point of the previous one, so the pieces of one street touch.
func (builder *indexBuilder) splitWay(points []geo.Point) []wayPart {
	var wayParts []wayPart
	var currentPart wayPart
	for i, point := range points {
		uat := builder.uatAt(point)
		var settlement *Settlement
		if uat != nil {
			settlement = builder.settlementAt(uat, point)
		}
		if i > 0 && (uat != currentPart.uat || settlement != currentPart.settlement) {
			wayParts = append(wayParts, currentPart)
			currentPart = wayPart{points: []geo.Point{points[i-1]}}
		}
		currentPart.uat, currentPart.settlement = uat, settlement
		currentPart.points = append(currentPart.points, point)
	}
	return append(wayParts, currentPart)
}

func (builder *indexBuilder) addArea(osmArea osm.Area) {
	if uat := builder.uatAt(osmArea.Point); uat != nil {
		if parsedName := address.ParseStreet(osmArea.Name); parsedName.NameKey != "" {
			uat.namedAreas.add(parsedName.NameKey, osmArea.Point)
		}
	}
}

func (builder *indexBuilder) addBlock(osmBlock osm.Block) {
	if uat := builder.uatAt(osmBlock.Point); uat != nil {
		uat.addBlock(osmBlock.BlockKey, osmBlock.StreetName, osmBlock.Point)
	}
}

// addPostcode files an address under its postal code, when it has a six-digit one.
func (uat *UAT) addPostcode(taggedPostcode string, point geo.Point) {
	if postcode := address.ParsePostcode(taggedPostcode); postcode != "" {
		uat.postcodes.add(postcode, point)
	}
}

// addBlock files a block under its name, with the street OSM tags it with.
func (uat *UAT) addBlock(blockKey, taggedStreet string, point geo.Point) {
	block := apartmentBlock{point: point}
	if parsedStreet := address.ParseStreet(taggedStreet); parsedStreet.Kind == address.NamedStreet {
		block.streetKey = parsedStreet.NameKey
	}
	uat.apartmentBlocks.add(blockKey, block)
}

// streetPieceFor returns the piece of the named street inside settlement, creating it.
func (builder *indexBuilder) streetPieceFor(settlement *Settlement, parsedStreet address.Street, osmName string) *streetPiece {
	piecesByName := builder.streetPieces[settlement.UAT]
	for _, existingPiece := range piecesByName[parsedStreet.NameKey] {
		if existingPiece.settlement == settlement && existingPiece.streetType == parsedStreet.Type {
			existingPiece.titled = existingPiece.titled || parsedStreet.Titled
			return existingPiece
		}
	}
	newPiece := &streetPiece{settlement: settlement, streetType: parsedStreet.Type, nameKey: parsedStreet.NameKey, nameWords: parsedStreet.NameWords, osmName: osmName, titled: parsedStreet.Titled}
	piecesByName.add(parsedStreet.NameKey, newPiece)
	builder.streetPieces[settlement.UAT] = piecesByName
	return newPiece
}

func (builder *indexBuilder) finish() {
	for _, uat := range builder.uats {
		// In name order, so that the streets, and each settlement's list of them, come out the
		// same on every run.
		for _, nameKey := range slices.Sorted(maps.Keys(builder.streetPieces[uat])) {
			uat.addStreets(nameKey, joinStreetPieces(builder.streetPieces[uat][nameKey]))
		}
		for _, settlement := range uat.settlements {
			settlement.HousesWithoutStreet.sort()
		}
		slices.SortFunc(uat.settlements, func(first, second *Settlement) int { return strings.Compare(first.NameKey, second.NameKey) })
	}
}

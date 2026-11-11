// Package osm extracts from an OpenStreetMap PBF extract of Romania the features the
// geocoder needs: the boundaries of the communes, towns and cities (UATs), settlements
// and their outlines, address points, named streets, named areas and apartment blocks.
// It only reads tags and geometry; matching is left to the places index.
package osm

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/qedus/osmpbf"
)

// Boundary is a UAT: a commune, town or city (an admin_level=8 subarea of a county), or a
// county that is a city divided into sectors rather than into UATs (București).
type Boundary struct {
	CountyName string // county name as tagged, e.g. "Cluj", "București"
	Name       string // UAT name as tagged, e.g. "Florești", "București"
	UATKind    address.UATKind
	// Rings holds outer and inner rings; a point is inside when it is inside an odd number
	// of them, which handles enclaves such as Bucharest inside Ilfov.
	Rings [][]geo.Point
}

// Outline is the area of a settlement: a city, town, village or hamlet mapped as an area
// or as a boundary below the UAT level, or a sector of a city divided into sectors.
type Outline struct {
	Name  string
	Rings [][]geo.Point
}

// Place is a settlement: a city, town, village or hamlet node.
type Place struct {
	Name     string
	PlaceTag string // the place tag: city, town, village or hamlet
	Point    geo.Point
}

// Address is a node or building with a house number, or with only a street: one that
// names a neighbourhood ("Strada Cartier Dorobanti 1") still says where that is.
type Address struct {
	Point       geo.Point
	StreetName  string // addr:street
	PlaceName   string // addr:place: village-wide numbering without streets
	CityName    string // addr:city
	HouseNumber string
	Postcode    string // addr:postcode
}

// StreetWay is one named highway way.
type StreetWay struct {
	Name string
	// OtherNames are the names it is also known by (see otherNameTags), as registers still
	// use a street's name from before a renaming.
	OtherNames []string
	Points     []geo.Point
}

// Area is a named district, industrial zone or tourist site.
type Area struct {
	Name  string
	Point geo.Point
}

// Block is a building named as an apartment block ("Bloc A2").
type Block struct {
	BlockKey   string // normalized block key, see address.BlockName
	StreetName string // addr:street, when tagged
	Point      geo.Point
}

type Extract struct {
	Boundaries []Boundary
	Outlines   []Outline
	Places     []Place
	Addresses  []Address
	Streets    []StreetWay
	Areas      []Area
	Blocks     []Block
}

// Load reads the PBF file in three passes: relations (boundaries), ways (boundary
// members, streets, buildings, areas) and nodes (coordinates, places, addresses). PBF
// files store nodes before ways before relations, so the passes cannot be merged.
func Load(pbfPath string) (*Extract, error) {
	started := time.Now()
	loader := extractLoader{pbfPath: pbfPath, isRingWay: map[int64]bool{}, nodePoints: map[int64]geo.Point{}, wayNodeIDs: map[int64][]int64{}}
	if err := loader.readRelations(); err != nil {
		return nil, err
	}
	if err := loader.readWays(); err != nil {
		return nil, err
	}
	if err := loader.readNodes(); err != nil {
		return nil, err
	}
	extract := loader.buildExtract()
	fmt.Printf("    OSM: %d boundaries, %d settlements, %d settlement outlines, %d addresses, %d street ways, %d areas, %d blocks in %v\n",
		len(extract.Boundaries), len(extract.Places), len(extract.Outlines), len(extract.Addresses), len(extract.Streets),
		len(extract.Areas), len(extract.Blocks), time.Since(started).Round(time.Millisecond))
	return extract, nil
}

type extractLoader struct {
	pbfPath string

	pendingBoundaries []pendingBoundary
	pendingOutlines   []pendingOutline
	isRingWay         map[int64]bool // ways that are members of a boundary or outline

	// wayNodeIDs holds the node lists of every way whose geometry is needed. nodePoints holds
	// an entry for every needed node (see needNodes), filled in by the node pass.
	wayNodeIDs map[int64][]int64
	nodePoints map[int64]geo.Point

	pendingStreets   []pendingNamedWay
	pendingAddresses []pendingAddress
	pendingAreas     []pendingNamedWay
	pendingBlocks    []pendingBlock

	extract Extract
}

type pendingBoundary struct {
	Boundary
	outerWayIDs, innerWayIDs []int64
}

type pendingOutline struct {
	osmName                  string
	outerWayIDs, innerWayIDs []int64 // of a relation
	nodeIDs                  []int64 // of a closed way
}

type pendingNamedWay struct {
	osmName       string
	otherOSMNames []string
	nodeIDs       []int64
}

type pendingAddress struct {
	Address
	nodeIDs []int64
}

type pendingBlock struct {
	Block
	nodeIDs []int64
}

func (loader *extractLoader) scanEntities(visit func(any)) error {
	return scanPBF(loader.pbfPath, visit)
}

// needNodes marks nodes whose coordinates the node pass must keep.
func (loader *extractLoader) needNodes(nodeIDs ...int64) {
	for _, nodeID := range nodeIDs {
		loader.nodePoints[nodeID] = geo.Point{}
	}
}

// nodePoint returns the coordinates of a needed node, false when the extract lacks the node.
func (loader *extractLoader) nodePoint(nodeID int64) (geo.Point, bool) {
	point := loader.nodePoints[nodeID]
	return point, point != geo.Point{}
}

// pointsOfNodes returns the points of the nodes, without those the extract lacks.
func (loader *extractLoader) pointsOfNodes(nodeIDs []int64) []geo.Point {
	linePoints := make([]geo.Point, 0, len(nodeIDs))
	for _, nodeID := range nodeIDs {
		if point, ok := loader.nodePoint(nodeID); ok {
			linePoints = append(linePoints, point)
		}
	}
	return linePoints
}

// romanianCounties is how many county-level units Romania has: 41 counties and București.
const romanianCountyCount = 42

func (loader *extractLoader) readRelations() error {
	var countyRelations []*osmpbf.Relation
	subareasByID := map[int64]*osmpbf.Relation{} // admin_level 8 and 9, to resolve county subareas

	err := loader.scanEntities(func(entity any) {
		relation, ok := entity.(*osmpbf.Relation)
		if !ok {
			return
		}
		if isSettlementArea(relation.Tags) {
			loader.addOutline(romanianName(relation.Tags), relation)
		}
		if relation.Tags["boundary"] != "administrative" {
			return
		}
		switch relation.Tags["admin_level"] {
		case "4":
			if strings.HasPrefix(relation.Tags["ISO3166-2"], "RO-") {
				countyRelations = append(countyRelations, relation)
			}
		case "8", "9":
			subareasByID[relation.ID] = relation
		}
	})
	if err != nil {
		return err
	}
	if len(countyRelations) != romanianCountyCount {
		return fmt.Errorf("%s: found %d Romanian counties, expected %d", loader.pbfPath, len(countyRelations), romanianCountyCount)
	}

	for _, countyRelation := range countyRelations {
		var uatRelations, sectorRelations []*osmpbf.Relation
		for _, member := range countyRelation.Members {
			if subarea, ok := subareasByID[member.ID]; ok && member.Type == osmpbf.RelationType && member.Role == "subarea" {
				if subarea.Tags["admin_level"] == "8" {
					uatRelations = append(uatRelations, subarea)
				} else {
					sectorRelations = append(sectorRelations, subarea)
				}
			}
		}
		if len(uatRelations) == 0 && len(sectorRelations) > 0 {
			// A county that is a city divided into sectors (București) is a single UAT whose
			// settlements are its sectors.
			loader.addBoundary(countyRelation, countyRelation)
			for _, sectorRelation := range sectorRelations {
				loader.addOutline(romanianName(sectorRelation.Tags), sectorRelation)
			}
			continue
		}
		for _, uatRelation := range uatRelations {
			loader.addBoundary(countyRelation, uatRelation)
		}
	}
	return nil
}

func (loader *extractLoader) addBoundary(countyRelation, uatRelation *osmpbf.Relation) {
	boundary := pendingBoundary{Boundary: Boundary{CountyName: romanianName(countyRelation.Tags), Name: romanianName(uatRelation.Tags), UATKind: uatKind(uatRelation.Tags["place"])}}
	boundary.outerWayIDs, boundary.innerWayIDs = loader.ringMembers(uatRelation)
	loader.pendingBoundaries = append(loader.pendingBoundaries, boundary)
}

func (loader *extractLoader) addOutline(osmName string, relation *osmpbf.Relation) {
	outline := pendingOutline{osmName: osmName}
	outline.outerWayIDs, outline.innerWayIDs = loader.ringMembers(relation)
	loader.pendingOutlines = append(loader.pendingOutlines, outline)
}

// ringMembers returns the outer and inner member ways of a boundary or multipolygon.
func (loader *extractLoader) ringMembers(relation *osmpbf.Relation) (outerWayIDs, innerWayIDs []int64) {
	for _, member := range relation.Members {
		switch {
		case member.Type == osmpbf.WayType && (member.Role == "outer" || member.Role == ""):
			outerWayIDs = append(outerWayIDs, member.ID)
		case member.Type == osmpbf.WayType && member.Role == "inner":
			innerWayIDs = append(innerWayIDs, member.ID)
		default:
			continue
		}
		loader.isRingWay[member.ID] = true
	}
	return outerWayIDs, innerWayIDs
}

func (loader *extractLoader) readWays() error {
	return loader.scanEntities(func(entity any) {
		way, ok := entity.(*osmpbf.Way)
		if !ok || len(way.NodeIDs) == 0 {
			return
		}
		wayTags := way.Tags
		geometryNeeded := loader.isRingWay[way.ID]
		if isSettlement(wayTags["place"]) && romanianName(wayTags) != "" && closedRing(way.NodeIDs) {
			loader.pendingOutlines = append(loader.pendingOutlines, pendingOutline{osmName: romanianName(wayTags), nodeIDs: way.NodeIDs})
			geometryNeeded = true
		}
		if osmName, otherOSMNames := streetNames(wayTags); wayTags["highway"] != "" && osmName != "" {
			loader.pendingStreets = append(loader.pendingStreets, pendingNamedWay{osmName: osmName, otherOSMNames: otherOSMNames, nodeIDs: way.NodeIDs})
			geometryNeeded = true
		}
		if wayAddresses := addressesFromTags(wayTags); len(wayAddresses) > 0 {
			for _, wayAddress := range wayAddresses {
				loader.pendingAddresses = append(loader.pendingAddresses, pendingAddress{Address: wayAddress, nodeIDs: way.NodeIDs})
			}
			geometryNeeded = true
		}
		if osmAreaName := areaName(wayTags); osmAreaName != "" {
			loader.pendingAreas = append(loader.pendingAreas, pendingNamedWay{osmName: osmAreaName, nodeIDs: way.NodeIDs})
			geometryNeeded = true
		}
		if taggedBlockKey := blockKey(wayTags); taggedBlockKey != "" {
			loader.pendingBlocks = append(loader.pendingBlocks, pendingBlock{Block: Block{BlockKey: taggedBlockKey, StreetName: wayTags["addr:street"]}, nodeIDs: way.NodeIDs})
			geometryNeeded = true
		}

		if geometryNeeded {
			loader.wayNodeIDs[way.ID] = way.NodeIDs
			loader.needNodes(way.NodeIDs...)
		}
	})
}

func (loader *extractLoader) readNodes() error {
	return loader.scanEntities(func(entity any) {
		node, ok := entity.(*osmpbf.Node)
		if !ok {
			return
		}
		nodePoint := geo.Point{Lat: node.Lat, Lon: node.Lon}
		if _, coordsNeeded := loader.nodePoints[node.ID]; coordsNeeded {
			loader.nodePoints[node.ID] = nodePoint
		}
		if len(node.Tags) == 0 {
			return
		}
		if osmPlaceName := romanianName(node.Tags); osmPlaceName != "" && isSettlement(node.Tags["place"]) {
			loader.extract.Places = append(loader.extract.Places, Place{Name: osmPlaceName, PlaceTag: node.Tags["place"], Point: nodePoint})
		}
		for _, nodeAddress := range addressesFromTags(node.Tags) {
			nodeAddress.Point = nodePoint
			loader.extract.Addresses = append(loader.extract.Addresses, nodeAddress)
		}
		if osmAreaName := areaName(node.Tags); osmAreaName != "" {
			loader.extract.Areas = append(loader.extract.Areas, Area{Name: osmAreaName, Point: nodePoint})
		}
	})
}

// buildExtract resolves way geometry now that every needed node has coordinates.
func (loader *extractLoader) buildExtract() *Extract {
	extract := &loader.extract
	for _, boundary := range loader.pendingBoundaries {
		if boundary.Rings = loader.relationRings(boundary.outerWayIDs, boundary.innerWayIDs); boundary.Rings == nil {
			continue
		}
		extract.Boundaries = append(extract.Boundaries, boundary.Boundary)
	}
	for _, outline := range loader.pendingOutlines {
		var outlineRings [][]geo.Point
		if outline.nodeIDs != nil {
			if closedWayRing := loader.pointsOfNodes(outline.nodeIDs); len(closedWayRing) == len(outline.nodeIDs) {
				outlineRings = [][]geo.Point{closedWayRing}
			}
		} else {
			outlineRings = loader.relationRings(outline.outerWayIDs, outline.innerWayIDs)
		}
		if outlineRings != nil {
			extract.Outlines = append(extract.Outlines, Outline{Name: outline.osmName, Rings: outlineRings})
		}
	}
	for _, street := range loader.pendingStreets {
		if streetPoints := loader.pointsOfNodes(street.nodeIDs); len(streetPoints) >= 2 {
			extract.Streets = append(extract.Streets, StreetWay{Name: street.osmName, OtherNames: street.otherOSMNames, Points: streetPoints})
		}
	}
	for _, wayAddress := range loader.pendingAddresses {
		if centroid, ok := geo.Centroid(loader.pointsOfNodes(wayAddress.nodeIDs)); ok {
			wayAddress.Point = centroid
			extract.Addresses = append(extract.Addresses, wayAddress.Address)
		}
	}
	for _, area := range loader.pendingAreas {
		if centroid, ok := geo.Centroid(loader.pointsOfNodes(area.nodeIDs)); ok {
			extract.Areas = append(extract.Areas, Area{Name: area.osmName, Point: centroid})
		}
	}
	for _, block := range loader.pendingBlocks {
		if centroid, ok := geo.Centroid(loader.pointsOfNodes(block.nodeIDs)); ok {
			block.Point = centroid
			extract.Blocks = append(extract.Blocks, block.Block)
		}
	}
	return extract
}

// relationRings assembles the outer and inner rings of a relation; nil when no outer ring closes.
func (loader *extractLoader) relationRings(outerWayIDs, innerWayIDs []int64) [][]geo.Point {
	outerRings := assembleRings(outerWayIDs, loader.wayNodeIDs, loader.nodePoints)
	innerRings := assembleRings(innerWayIDs, loader.wayNodeIDs, loader.nodePoints)
	if len(outerRings) == 0 {
		return nil
	}
	return append(outerRings, innerRings...)
}

// addressesFromTags returns one address per house number ("12;14" is two houses), or one
// without a number when the feature has only a street.
func addressesFromTags(tags map[string]string) []Address {
	unnumberedAddress := Address{
		StreetName: tags["addr:street"],
		PlaceName:  tags["addr:place"],
		CityName:   tags["addr:city"],
		Postcode:   tags["addr:postcode"],
	}
	var addresses []Address
	for _, houseNumber := range strings.Split(tags["addr:housenumber"], ";") {
		if houseNumber = strings.TrimSpace(houseNumber); houseNumber != "" {
			numberedAddress := unnumberedAddress
			numberedAddress.HouseNumber = houseNumber
			addresses = append(addresses, numberedAddress)
		}
	}
	if len(addresses) == 0 && unnumberedAddress.StreetName != "" {
		addresses = append(addresses, unnumberedAddress)
	}
	return addresses
}

// otherNameTags hold the other names of a street: its Romanian name where its name is in
// another language or differs (Strada Tomcsa Sándor is Strada Insulei), its Hungarian
// name, which the register sometimes writes in Hungarian-speaking towns (RÉT for Strada
// Poienii, Rét utca), its name before a renaming (Bulevardul Regele Ferdinand in Baia Mare
// was Strada Grănicerilor), a common variant, the local, official or short form. Former
// names in other languages ("old_name:hu") and the dated ones ("old_name:1938",
// "old_name:-1990") are left out: the register writes the names of after 1990.
var otherNameTags = []string{"name:ro", "name:hu", "old_name", "alt_name", "loc_name", "official_name", "short_name"}

// romanianName is a boundary's or settlement's Romanian name (name:ro), which the register
// writes, where OSM's name is in another language (Sepsiszentgyörgy for Sfântu Gheorghe);
// else its name.
func romanianName(tags map[string]string) string {
	if romanian := tags["name:ro"]; romanian != "" {
		return romanian
	}
	return tags["name"]
}

// roadRefPattern is the number of a national, county or European road (DN69, DJ 103A, E60),
// which the register writes roads by.
var roadRefPattern = regexp.MustCompile(`(?i)^(dn|dj|dc|e)\s?\d+[a-z]?$`)

// streetNames returns a way's name and its other names (see otherNames). A road's numbers
// (its ref tag: DN69 for Calea Aradului) are other names of it, or its name when it has no
// other.
func streetNames(tags map[string]string) (osmName string, otherOSMNames []string) {
	osmName, otherOSMNames = tags["name"], otherNames(tags)
	for _, roadRef := range strings.Split(tags["ref"], ";") {
		if roadRef = strings.TrimSpace(roadRef); roadRefPattern.MatchString(roadRef) {
			if osmName == "" {
				osmName = roadRef
			} else {
				otherOSMNames = append(otherOSMNames, roadRef)
			}
		}
	}
	return osmName, otherOSMNames
}

// otherNames returns the names in a feature's otherNameTags, each value split at ";" as
// OSM lists several names, without the feature's own name.
func otherNames(tags map[string]string) []string {
	var otherOSMNames []string
	for _, nameTag := range otherNameTags {
		for _, otherName := range strings.Split(tags[nameTag], ";") {
			if otherName = strings.TrimSpace(otherName); otherName != "" && otherName != tags["name"] && !slices.Contains(otherOSMNames, otherName) {
				otherOSMNames = append(otherOSMNames, otherName)
			}
		}
	}
	return otherOSMNames
}

// areaName returns the name of a district, industrial/commercial zone or tourist site.
// Amenities and shops are left out: their names are too generic to match on.
func areaName(tags map[string]string) string {
	osmName := tags["name"]
	if osmName == "" {
		return ""
	}
	switch {
	case tags["place"] == "suburb" || tags["place"] == "neighbourhood" || tags["place"] == "quarter":
		return osmName
	case tags["landuse"] == "industrial" || tags["landuse"] == "commercial" || tags["landuse"] == "retail":
		return osmName
	case tags["industrial"] != "" || tags["tourism"] != "":
		return osmName
	}
	return ""
}

func blockKey(tags map[string]string) string {
	if tags["building"] == "" {
		return ""
	}
	if parsedBlockKey := address.ParseBlock(tags["addr:block"]); parsedBlockKey != "" {
		return parsedBlockKey
	}
	if parsedBlockKey := address.BlockName(tags["name"]); parsedBlockKey != "" {
		return parsedBlockKey
	}
	return address.BlockName(tags["addr:housename"])
}

// isSettlement reports whether a place tag denotes a settlement.
func isSettlement(placeTag string) bool {
	switch placeTag {
	case "city", "town", "village", "hamlet":
		return true
	}
	return false
}

// isSettlementArea reports whether a relation outlines a settlement: a place mapped as a
// multipolygon, or a boundary below the UAT level. UAT boundaries carry place=city or town
// too, but they cover the whole UAT, its villages included.
func isSettlementArea(tags map[string]string) bool {
	if !isSettlement(tags["place"]) || tags["name"] == "" {
		return false
	}
	switch {
	case tags["type"] == "multipolygon":
		return true
	case tags["boundary"] == "administrative":
		return tags["admin_level"] == "9" || tags["admin_level"] == "10"
	}
	return false
}

func uatKind(placeTag string) address.UATKind {
	switch placeTag {
	case "city":
		return address.Municipiu
	case "town":
		return address.Oras
	case "municipality":
		return address.Comuna
	}
	return address.UnknownKind
}

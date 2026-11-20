// Package places is the map the geocoder places companies on: it reads the OpenStreetMap
// extract (../sources/osm) and indexes its features by the administrative unit (UAT) they lie in
// and, inside it, by settlement or Bucharest sector, so that a register address is only
// ever compared with the streets, houses and places of its own locality. It answers
// lookups; the decisions about which match to trust belong to the geocoder.
//
// What the geocoder reads: index.go holds the index and what the geocoder asks of it,
// streets.go and numbers.go the streets and house numbers it finds, and street_index.go
// the keys streets are looked up by. How it is built: build.go fills it from an OSM
// extract, build_streets.go joins OSM ways and house tags into streets, and
// street_numbering.go finds the line each street's house numbers run along.
package places

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/sources/osm"
)

// Index holds the UATs of Romania and, filed under each, its settlements, streets, houses,
// named areas and apartment blocks.
type Index struct {
	uats              []*UAT
	uatsByName        countyNameIndex[*UAT]
	settlementsByName countyNameIndex[*Settlement]
}

// UAT is a commune, town or city, or Bucharest as a whole.
type UAT struct {
	NameKey   string // normalized name
	Kind      address.UATKind
	countyKey string // normalized county name
	osmName   string // as tagged in OSM
	boundary  []*geo.Polygon

	settlementsByKey map[string]*Settlement
	settlements      []*Settlement // sorted by name key

	streetIndex // its streets, by every key a name lookup compares (street_index.go)

	namedAreas multimap[geo.Point] // named areas, by name
	// namedAreaAddresses are the addresses OSM tags with an area's name rather than a street's
	// ("Strada Cartier Dorobanți 2", Bl. E16), by the area's name.
	namedAreaAddresses multimap[geo.Point]
	apartmentBlocks    multimap[apartmentBlock] // apartment blocks, by block name
	postcodes          multimap[geo.Point]      // addresses, by postal code
}

// apartmentBlock is an apartment block OSM names ("Bl. E16"), with the name key of the street it
// tags it with, "" for none.
type apartmentBlock struct {
	point     geo.Point
	streetKey string
}

// Settlement is a village, town or city of a UAT, or a sector of Bucharest.
type Settlement struct {
	UAT      *UAT
	OSMName  string
	NameKey  string
	placeTag string // the OSM place tag of its node, "" when known only by an outline
	// Centre is the place node; for a settlement known only by its outline, the mean of
	// the outline's corners.
	Centre geo.Point
	// HousesWithoutStreet are the houses OSM numbers in the settlement itself (addr:place)
	// rather than on a street: villages numbered across the whole village ("Sat Lunca nr.
	// 145"). Most settlements have none.
	HousesWithoutStreet HouseNumbers
	// outlines is the settlement's area, when OSM maps it.
	outlines []*geo.Polygon
	// streetSections are the stretches of its named streets inside it.
	streetSections []*Section
}

// IsVillage reports whether OSM tags the settlement as a village or hamlet.
func (settlement *Settlement) IsVillage() bool {
	return settlement.placeTag == "village" || settlement.placeTag == "hamlet"
}

// Outlined reports whether OSM maps the settlement's area.
func (settlement *Settlement) Outlined() bool { return len(settlement.outlines) > 0 }

// DistanceMeters returns how far point lies from the settlement: from its outline when it has
// one (0 inside), otherwise from its centre.
func (settlement *Settlement) DistanceMeters(point geo.Point) float64 {
	if !settlement.Outlined() {
		return geo.DistanceMeters(settlement.Centre, point)
	}
	nearestMeters := math.Inf(1)
	for _, outline := range settlement.outlines {
		nearestMeters = min(nearestMeters, outline.DistanceMeters(point))
	}
	return nearestMeters
}

// PointOnStreets returns the point at fraction (0 to 1) of the combined length of the
// settlement's named streets; false when OSM names none of them.
func (settlement *Settlement) PointOnStreets(fraction float64) (geo.Point, bool) {
	var lines [][]geo.Point
	totalMeters := 0.0
	for _, section := range settlement.streetSections {
		for _, line := range section.Lines {
			lines = append(lines, line)
			totalMeters += geo.LengthMeters(line)
		}
	}
	if totalMeters == 0 {
		return geo.Point{}, false
	}
	meters := fraction * totalMeters
	for _, line := range lines {
		lineMeters := geo.LengthMeters(line)
		if meters <= lineMeters {
			return geo.PointAlong(line, meters), true
		}
		meters -= lineMeters
	}
	return lines[len(lines)-1][len(lines[len(lines)-1])-1], true
}

// Build indexes the extract's features by the UAT and settlement they lie in. Features
// outside every UAT (neighbouring countries in the extract, the Black Sea, gaps between
// boundaries) are left out.
func Build(extract *osm.Extract) *Index { return build(extract).Index }

// Load reads the OSM extract at pbfPath and indexes its features.
func Load(pbfPath string) (*Index, error) {
	extract, err := osm.Load(pbfPath)
	if err != nil {
		return nil, fmt.Errorf("load OSM extract: %w", err)
	}
	index := Build(extract)
	// Romania has 3181 UATs; far fewer means a truncated or wrong extract.
	if len(index.uats) < 3000 {
		return nil, fmt.Errorf("only %d UATs in %s, expected about 3180", len(index.uats), pbfPath)
	}
	fmt.Printf("    %d UATs\n", len(index.uats))
	return index, nil
}

// UATsNamed returns the UATs of a county with the given normalized name.
func (index *Index) UATsNamed(countyKey, uatKey string) []*UAT {
	return index.uatsByName.get(countyKey, uatKey)
}

// SettlementsNamed returns the settlements of a county with the given normalized name.
func (index *Index) SettlementsNamed(countyKey, settlementKey string) []*Settlement {
	return index.settlementsByName.get(countyKey, settlementKey)
}

// UATsWithStreet returns the UATs of a county with a street of the given name key.
func (index *Index) UATsWithStreet(countyKey, streetKey string) []*UAT {
	var uats []*UAT
	for _, uat := range index.uats {
		if uat.countyKey == countyKey && len(uat.StreetsNamed(streetKey)) > 0 {
			uats = append(uats, uat)
		}
	}
	return uats
}

// UATsWithSettlements returns the UATs of a county that have a settlement named by each of
// settlementKeys.
func (index *Index) UATsWithSettlements(countyKey string, settlementKeys []string) []*UAT {
	var uats []*UAT
	for _, uat := range index.uats {
		if uat.countyKey == countyKey && !slices.ContainsFunc(settlementKeys, func(settlementKey string) bool { return uat.Settlement(settlementKey) == nil }) {
			uats = append(uats, uat)
		}
	}
	return uats
}

// Contains reports whether point lies inside the UAT.
func (uat *UAT) Contains(point geo.Point) bool {
	for _, polygon := range uat.boundary {
		if polygon.Contains(point) {
			return true
		}
	}
	return false
}

// OSMName is the UAT's name as tagged in OSM.
func (uat *UAT) OSMName() string { return uat.osmName }

// Centre is where the map writes the UAT's name: its namesake settlement, or else (as for
// Bucharest, made of sectors) the mean of its settlements' centres; false without either.
func (uat *UAT) Centre() (geo.Point, bool) {
	if seat := uat.Settlement(uat.NameKey); seat != nil {
		return seat.Centre, true
	}
	if len(uat.settlements) == 0 {
		return geo.Point{}, false
	}
	var centre geo.Point
	for _, settlement := range uat.settlements {
		centre.Lat += settlement.Centre.Lat / float64(len(uat.settlements))
		centre.Lon += settlement.Centre.Lon / float64(len(uat.settlements))
	}
	return centre, true
}

// Settlement returns the settlement with the given normalized name. Without an exact
// match it compares folded spellings, then names that only add words ("Fundeni -
// Dobroești" for Fundeni); either must single out one settlement.
func (uat *UAT) Settlement(settlementKey string) *Settlement {
	if settlement, ok := uat.settlementsByKey[settlementKey]; ok {
		return settlement
	}
	foldedKey := address.Fold(settlementKey)
	for _, sameName := range []func(*Settlement) bool{
		func(settlement *Settlement) bool { return address.Fold(settlement.NameKey) == foldedKey },
		func(settlement *Settlement) bool { return strings.HasPrefix(settlement.NameKey, settlementKey+" ") },
	} {
		switch matching := uat.settlementsWhere(sameName); len(matching) {
		case 0:
			continue
		case 1:
			return matching[0]
		default:
			return nil // do not guess between settlements
		}
	}
	return nil
}

func (uat *UAT) settlementsWhere(match func(*Settlement) bool) []*Settlement {
	var matching []*Settlement
	for _, settlement := range uat.settlements {
		if match(settlement) {
			matching = append(matching, settlement)
		}
	}
	return matching
}

// SettlementEnding returns the settlement whose name ends the street name tokens, compared
// as street names are (address.ParseStreet: TOHANUL NOU for Tohanu Nou), and the tokens
// before it; nil when no settlement, or more than one, ends them.
func (uat *UAT) SettlementEnding(streetTokens []string) (*Settlement, []string) {
	for wordCount := len(streetTokens) - 1; wordCount >= 1; wordCount-- {
		lastWords := strings.Join(streetTokens[len(streetTokens)-wordCount:], " ")
		namedLastWords := func(settlement *Settlement) bool { return address.ParseStreet(settlement.OSMName).NameKey == lastWords }
		switch matching := uat.settlementsWhere(namedLastWords); len(matching) {
		case 0:
			continue
		case 1:
			return matching[0], streetTokens[:len(streetTokens)-wordCount]
		default:
			return nil, nil
		}
	}
	return nil, nil
}

// AreasNamed returns the points of the named area: OSM's own, or else those of the
// addresses OSM tags with the area's name (see namedAreaAddresses).
func (uat *UAT) AreasNamed(areaKey string) []geo.Point {
	if points := uat.namedAreas[areaKey]; len(points) > 0 {
		return points
	}
	return uat.namedAreaAddresses[areaKey]
}

// BlocksNamed returns the blocks of that name, whatever street OSM tags them with.
func (uat *UAT) BlocksNamed(blockKey string) []geo.Point {
	return uat.blocksWhere(blockKey, func(apartmentBlock) bool { return true })
}

// BlocksNamedOn returns the blocks of that name OSM tags with the street of that name key.
func (uat *UAT) BlocksNamedOn(blockKey, streetKey string) []geo.Point {
	return uat.blocksWhere(blockKey, func(block apartmentBlock) bool { return block.streetKey == streetKey })
}

// BlocksNamedUntagged returns the blocks of that name OSM tags with no street.
func (uat *UAT) BlocksNamedUntagged(blockKey string) []geo.Point {
	return uat.blocksWhere(blockKey, func(block apartmentBlock) bool { return block.streetKey == "" })
}

func (uat *UAT) blocksWhere(blockKey string, match func(apartmentBlock) bool) []geo.Point {
	var points []geo.Point
	for _, block := range uat.apartmentBlocks[blockKey] {
		if match(block) {
			points = append(points, block.point)
		}
	}
	return points
}

// PostcodePoints returns the addresses of the UAT tagged with the six-digit postal code.
// OSM tags some addresses with addr:postcode; in towns a code covers a street or a few
// blocks, so where a code's addresses lie tells same-named streets apart.
func (uat *UAT) PostcodePoints(postcode string) []geo.Point { return uat.postcodes[postcode] }

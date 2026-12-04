// Package placement_rules places a register address on the map once its locality and street
// are known: it tries the rules of its ladder, from the exact building down to the centre
// of the locality, and takes the first whose point lies inside the address's UAT. The
// rules place the address by its house number (houses.go), by its house number along its
// street when OSM does not have the house (number_along_street.go), by its street
// (street.go), or by the area or locality it names (areas.go).
package placement_rules

import (
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode/street_match"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/overture"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/places"
)

// Precision says how exactly a company was placed. It is stored in
// companies.geocode_precision; lower is better, 0 means not placed.
type Precision int16

const (
	Unresolved   Precision = 0
	Rooftop      Precision = 1 // the building with the company's house number or block
	Overture     Precision = 2 // the company's own Overture place at its address (overture.go)
	Interpolated Precision = 3 // between or next to neighbouring house numbers
	StreetLevel  Precision = 4 // somewhere on the company's street
	AreaLevel    Precision = 5 // a named district, suburb, industrial zone or resort
	LocalityOnly Precision = 6 // the centre of the village or small place the register names
)

func (precision Precision) String() string {
	return []string{"unresolved", "rooftop", "overture", "interpolated", "street", "area", "locality"}[precision]
}

// Tuning. Every threshold of the rules is here; those of the street match are in
// ../street_match/street_match.go.
const (
	// Interpolation between two houses on the same side of the street, or of a village
	// numbered without streets.
	maxInterpolationGap    = 20    // house numbers between the two neighbours
	maxInterpolationMeters = 400.0 // distance between the two neighbours
	// Using a neighbouring house on the same side as is.
	maxNearestGap = 4
	// Points that should be one place (a house number tagged twice, a block name, an area
	// mapped as several polygons) are ambiguous when farther apart than this.
	maxSamePlaceMeters = 100.0
	maxSameAreaMeters  = 1500.0
	// A block named like the company's block must be this close to the area the register
	// names (to its nearest point: the area's centre, or one of the addresses tagged with
	// it), a neighbourhood being about this wide.
	maxBlockToAreaMeters = 1000.0
)

// PlacementQuery is the address to place, with its locality and street already looked up.
type PlacementQuery struct {
	RegisterAddress address.Address
	UAT             *places.UAT
	Settlement      *places.Settlement // nil when the register does not name a known settlement
	// ImpliedSettlement is set when the register names only a town ("Municipiul X") and
	// Settlement is the town itself: the address may lie anywhere in the UAT.
	ImpliedSettlement bool
	MatchedStreet     *street_match.MatchedStreet // nil when the address has no street or it was not found
	// StreetNameFound is set when OSM has a street of the register's name in the UAT, whether
	// or not it could be told apart from its namesakes.
	StreetNameFound bool
	// ScatterSeed picks where in a place the centre rules put the company (see scatter): the
	// company's CUI, so that it keeps its point.
	ScatterSeed uint64
	// HighestNumberOnStreet is the highest house number the register or OSM gives on
	// MatchedStreet, which a number OSM does not have is placed against
	// (number_along_street.go).
	HighestNumberOnStreet int
	// OverturePlaces are Overture's places of the company's name (overture.go).
	OverturePlaces []*overture.Place
}

// Placement is where an address was placed and why.
type Placement struct {
	Point     geo.Point
	Precision Precision
	RuleName  string // the rule that placed it, or why nothing could
	Detail    string // human-readable explanation for the report
}

// placementRule places an address or reports that it cannot.
type placementRule struct {
	name      string
	precision Precision
	place     func(placementQuery *PlacementQuery) (geo.Point, string, bool)
}

// placementLadder lists the rules from most to least precise. The first rule that returns a
// point inside the company's UAT wins; when none does, the company is left off the map. The
// last ones are guesses: the centre of the village, or of the place, the register names.
var placementLadder = []placementRule{
	{"house", Rooftop, placeAtHouse},
	{"street.block", Rooftop, placeAtStreetBlock},
	{"overture", Overture, placeAtOverturePlace},
	{"interpolated", Interpolated, placeInterpolated},
	{"nearest_house", Interpolated, placeAtNearestHouse},
	{"number_along_street", StreetLevel, placeNumberAlongStreet},
	{"street", StreetLevel, placeAtStreetAnchor},
	{"area.block", Rooftop, placeAtAreaBlock},
	{"area", AreaLevel, placeAtNamedArea},
	{"area.locality", AreaLevel, placeAtLocalityArea},
	{"village.centre", LocalityOnly, placeAtVillageCentre},
	{"locality.centre", LocalityOnly, placeAtLocalityCentre},
}

// Place places the address by the first rule of the ladder whose point lies inside its
// UAT: a feature of the UAT that lies on or past its border is distrusted.
func Place(placementQuery *PlacementQuery) Placement {
	for _, placementRule := range placementLadder {
		if point, detail, ok := placementRule.place(placementQuery); ok && placementQuery.UAT.Contains(point) {
			return Placement{Point: point, Precision: placementRule.precision, RuleName: placementRule.name, Detail: detail}
		}
	}
	return Placement{RuleName: "unresolved.no_rule"}
}

// FoundOnStreet reports whether the address itself is found on matchedStreet: its house,
// its block, or a place between or next to its neighbouring numbers (see
// street_match.StreetQuery.FoundOnStreet).
func FoundOnStreet(placementQuery *PlacementQuery, matchedStreet *street_match.MatchedStreet) bool {
	queryOnStreet := *placementQuery
	queryOnStreet.MatchedStreet = matchedStreet
	for _, onStreetRule := range []func(*PlacementQuery) (geo.Point, string, bool){placeAtHouse, placeAtStreetBlock, placeInterpolated, placeAtNearestHouse} {
		if point, _, ok := onStreetRule(&queryOnStreet); ok && placementQuery.UAT.Contains(point) {
			return true
		}
	}
	return false
}

// samePlace returns the centre of points that all denote one place, or false when there
// are none or they are too far apart to be one place.
func samePlace(points []geo.Point) (geo.Point, bool) {
	if len(points) == 0 || geo.MaxSpreadMeters(points) > maxSamePlaceMeters {
		return geo.Point{}, false
	}
	return geo.Centroid(points)
}

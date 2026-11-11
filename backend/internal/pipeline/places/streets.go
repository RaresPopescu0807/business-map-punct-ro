package places

import "github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"

// Street is one physical street of a UAT: the same-named OSM ways of one type that
// connect, with the houses tagged with its name. Two streets with the same name that do
// not connect (a "Principală" in each village) are two Streets.
type Street struct {
	Section   // the whole street
	Type      string
	NameKey   string
	NameWords []string
	OSMName   string // as tagged in OSM, for reports
	// Titled is set when OSM writes a rank or profession before the name (see
	// address.Street.Titled).
	Titled bool
	// otherNameKeys are the name keys of the names it is also known by (see
	// osm.StreetWay.OtherNames).
	otherNameKeys []string
	// sections splits the street by the settlements or sectors it runs through.
	sections map[*Settlement]*Section
	// NumberingLine is the line the street's house numbers run along: its longest run of
	// ways joined end to end; nil when the street has no ways (street_numbering.go).
	NumberingLine []geo.Point
	// NumberingDirection is 1 when the street's OSM house numbers grow along NumberingLine,
	// -1 when they grow against it, 0 when its houses do not say.
	NumberingDirection int
}

// Section is a street, or the stretch of it inside one settlement or sector.
type Section struct {
	Lines  [][]geo.Point
	Houses HouseNumbers
	// Anchor represents the street when the house is not known: the point of the street
	// nearest to the middle of its geometry, or the middle of its houses.
	Anchor geo.Point
}

// In returns the stretch of the street inside settlement, nil when the street does not reach it.
func (street *Street) In(settlement *Settlement) *Section { return street.sections[settlement] }

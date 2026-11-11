package places

import (
	"slices"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
)

// While the index is built, each OSM way and house tag becomes a piece of a street, within
// one settlement or sector; finish joins the pieces of each name into Streets here.

// maxTouchMeters is how close two pieces must come to be one street. The index
// starts each piece of a way where the previous one ended, so pieces of one way touch
// exactly; house tags lie a few dozen metres from their street.
const maxTouchMeters = 100.0

// maxStretchGapMeters is how far apart two stretches of one street may end and still be one
// street: a street broken by a junction or a piece under another name (Drumul de Centură
// in Galați, whose two stretches end 594 m apart on Strada Brăilei).
const maxStretchGapMeters = 800.0

// streetPiece is a street within one settlement or sector, as built from OSM ways and house
// tags; finish joins the pieces into Streets.
type streetPiece struct {
	settlement    *Settlement
	streetType    string
	nameKey       string
	nameWords     []string
	osmName       string
	titled        bool
	otherNameKeys []string
	lines         [][]geo.Point
	houses        HouseNumbers
}

// appendMissing appends to keys the newKeys it does not hold yet.
func appendMissing(keys []string, newKeys ...string) []string {
	for _, key := range newKeys {
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	return keys
}

// joinStreetPieces turns the pieces of one name into streets:
//
//  1. ways of the same type that touch are one street;
//  2. ways without a type join the one street they touch;
//  3. stretches of the same type, or one of them without a type, that end within
//     maxStretchGapMeters of each other are one street;
//  4. house tags join the one street they lie next to, whatever type they name: OSM houses
//     often carry the street name without its type, or with another one.
//
// A piece that touches no street, or several, becomes a street of its own.
func joinStreetPieces(streetPieces []*streetPiece) []*Street {
	var pieceGroups [][]*streetPiece
	var untypedPieces, houseOnlyPieces []*streetPiece
	for _, streetPiece := range streetPieces {
		switch {
		case len(streetPiece.lines) == 0:
			houseOnlyPieces = append(houseOnlyPieces, streetPiece)
		case streetPiece.streetType == "":
			untypedPieces = append(untypedPieces, streetPiece)
		default:
			pieceGroups = joinTypedPiece(pieceGroups, streetPiece)
		}
	}
	for _, streetPiece := range untypedPieces {
		pieceGroups = attachPiece(pieceGroups, streetPiece)
	}
	pieceGroups = joinStretches(pieceGroups)
	for _, streetPiece := range houseOnlyPieces {
		pieceGroups = attachPiece(pieceGroups, streetPiece)
	}

	streets := make([]*Street, 0, len(pieceGroups))
	for _, pieceGroup := range pieceGroups {
		streets = append(streets, newStreet(pieceGroup))
	}
	return streets
}

// joinTypedPiece adds a typed piece to the groups of its type that it touches, merging them.
func joinTypedPiece(pieceGroups [][]*streetPiece, typedPiece *streetPiece) [][]*streetPiece {
	return mergePieceGroups(pieceGroups, typedPiece, func(i int) bool {
		return pieceGroups[i][0].streetType == typedPiece.streetType && touchesPieceGroup(typedPiece, pieceGroups[i])
	})
}

// mergePieceGroups makes addedPiece and the groups that joinsGroup picks, by index, one
// group, which it puts after the others.
func mergePieceGroups(pieceGroups [][]*streetPiece, addedPiece *streetPiece, joinsGroup func(i int) bool) [][]*streetPiece {
	mergedGroup := []*streetPiece{addedPiece}
	var otherGroups [][]*streetPiece
	for i, pieceGroup := range pieceGroups {
		if joinsGroup(i) {
			mergedGroup = append(mergedGroup, pieceGroup...)
		} else {
			otherGroups = append(otherGroups, pieceGroup)
		}
	}
	return append(otherGroups, mergedGroup)
}

// attachPiece joins attachedPiece to the street it touches, merging the touched groups that
// are one street with it. When it touches streets of several types, the ones of its own type
// win, then the main streets over the small ones named after them; if that leaves more
// than one type, attachedPiece becomes a street of its own.
func attachPiece(pieceGroups [][]*streetPiece, attachedPiece *streetPiece) [][]*streetPiece {
	var touchingGroups []int
	for i, pieceGroup := range pieceGroups {
		if touchesPieceGroup(attachedPiece, pieceGroup) {
			touchingGroups = append(touchingGroups, i)
		}
	}
	for _, preferred := range []func(streetType string) bool{
		func(streetType string) bool {
			return attachedPiece.streetType != "" && streetType == attachedPiece.streetType
		},
		func(streetType string) bool { return !address.IsSecondaryType(streetType) },
	} {
		if preferredGroups := slices.DeleteFunc(slices.Clone(touchingGroups), func(i int) bool { return !preferred(pieceGroupType(pieceGroups[i])) }); len(preferredGroups) > 0 {
			touchingGroups = preferredGroups
		}
	}
	streetTypes := map[string]bool{}
	for _, i := range touchingGroups {
		if streetType := pieceGroupType(pieceGroups[i]); streetType != "" {
			streetTypes[streetType] = true
		}
	}
	if len(touchingGroups) == 0 || len(streetTypes) > 1 {
		return append(pieceGroups, []*streetPiece{attachedPiece})
	}
	return mergePieceGroups(pieceGroups, attachedPiece, func(i int) bool { return slices.Contains(touchingGroups, i) })
}

// joinStretches merges the groups that are stretches of one street (see joinStreetPieces).
func joinStretches(pieceGroups [][]*streetPiece) [][]*streetPiece {
	for i := 0; i < len(pieceGroups); i++ {
		for j := i + 1; j < len(pieceGroups); j++ {
			if stretchesOfOne(pieceGroups[i], pieceGroups[j]) {
				pieceGroups[i] = append(pieceGroups[i], pieceGroups[j]...)
				pieceGroups = slices.Delete(pieceGroups, j, j+1)
				j = i // the merged group may now reach groups it did not
			}
		}
	}
	return pieceGroups
}

// stretchesOfOne reports whether two groups of ways are stretches of one street: of the
// same type, or one of them without a type, and one ending within maxStretchGapMeters of
// the other (Bulevardul and Splaiul Unirii stay apart).
func stretchesOfOne(firstGroup, secondGroup []*streetPiece) bool {
	firstType, secondType := pieceGroupType(firstGroup), pieceGroupType(secondGroup)
	if firstType != secondType && firstType != "" && secondType != "" {
		return false
	}
	return endsNear(firstGroup, secondGroup) || endsNear(secondGroup, firstGroup)
}

// endsNear reports whether a way of pieceGroup ends within maxStretchGapMeters of
// otherGroup's ways.
func endsNear(pieceGroup, otherGroup []*streetPiece) bool {
	var otherLines [][]geo.Point
	for _, streetPiece := range otherGroup {
		otherLines = append(otherLines, streetPiece.lines...)
	}
	for _, streetPiece := range pieceGroup {
		for _, line := range streetPiece.lines {
			for _, end := range []geo.Point{line[0], line[len(line)-1]} {
				if _, meters, ok := geo.NearestOnLines(end, otherLines); ok && meters <= maxStretchGapMeters {
					return true
				}
			}
		}
	}
	return false
}

// pieceGroupType is the type of a group's ways, else of its house tags, "" when untyped.
func pieceGroupType(pieceGroup []*streetPiece) string {
	houseStreetType := ""
	for _, streetPiece := range pieceGroup {
		if streetPiece.streetType != "" && len(streetPiece.lines) > 0 {
			return streetPiece.streetType
		}
		if houseStreetType == "" {
			houseStreetType = streetPiece.streetType
		}
	}
	return houseStreetType
}

func touchesPieceGroup(streetPiece *streetPiece, pieceGroup []*streetPiece) bool {
	for _, groupPiece := range pieceGroup {
		if touches(streetPiece, groupPiece) || touches(groupPiece, streetPiece) {
			return true
		}
	}
	return false
}

// touches reports whether an end of streetPiece's ways, or one of its houses, lies next to
// otherPiece.
func touches(streetPiece, otherPiece *streetPiece) bool {
	var endsAndHouses []geo.Point
	for _, line := range streetPiece.lines {
		endsAndHouses = append(endsAndHouses, line[0], line[len(line)-1])
	}
	for _, house := range streetPiece.houses.sortedHouses {
		endsAndHouses = append(endsAndHouses, house.Point)
	}
	for _, point := range endsAndHouses {
		if _, meters, ok := geo.NearestOnLines(point, otherPiece.lines); ok && meters <= maxTouchMeters {
			return true
		}
		for _, house := range otherPiece.houses.sortedHouses {
			if geo.DistanceMeters(point, house.Point) <= maxTouchMeters {
				return true
			}
		}
	}
	return false
}

func newStreet(pieceGroup []*streetPiece) *Street {
	street := &Street{NameKey: pieceGroup[0].nameKey, NameWords: pieceGroup[0].nameWords, OSMName: pieceGroup[0].osmName, sections: map[*Settlement]*Section{}}
	street.Type = pieceGroupType(pieceGroup)
	for _, streetPiece := range pieceGroup { // the name of a way of that type, else of a house tag
		if streetPiece.streetType == street.Type {
			street.OSMName = streetPiece.osmName
			if len(streetPiece.lines) > 0 {
				break
			}
		}
	}
	for _, streetPiece := range pieceGroup {
		street.Titled = street.Titled || streetPiece.titled
		street.otherNameKeys = appendMissing(street.otherNameKeys, streetPiece.otherNameKeys...)
		section := street.sections[streetPiece.settlement]
		if section == nil {
			section = &Section{}
			street.sections[streetPiece.settlement] = section
			streetPiece.settlement.streetSections = append(streetPiece.settlement.streetSections, section)
		}
		section.Lines = append(section.Lines, streetPiece.lines...)
		street.Lines = append(street.Lines, streetPiece.lines...)
		section.Houses.merge(streetPiece.houses)
		street.Houses.merge(streetPiece.houses)
	}
	street.finish()
	street.NumberingLine = longestJoinedLine(street.Lines)
	street.NumberingDirection = numberingDirection(street.NumberingLine, street.Houses.sortedHouses)
	for _, section := range street.sections {
		section.finish()
	}
	return street
}

func (section *Section) finish() {
	section.Houses.sort()
	section.Anchor = anchor(section.Lines, section.Houses.sortedHouses)
}

// anchor picks the street point nearest to the middle of the street's geometry, or the
// middle of its houses when OSM has houses but no geometry for it.
func anchor(lines [][]geo.Point, houses []House) geo.Point {
	var linePoints []geo.Point
	for _, line := range lines {
		linePoints = append(linePoints, line...)
	}
	if len(linePoints) > 0 {
		middle, _ := geo.Centroid(linePoints)
		point, _, _ := geo.NearestOnLines(middle, lines)
		return point
	}
	points := make([]geo.Point, len(houses))
	for i, house := range houses {
		points[i] = house.Point
	}
	middle, _ := geo.Centroid(points)
	return middle
}

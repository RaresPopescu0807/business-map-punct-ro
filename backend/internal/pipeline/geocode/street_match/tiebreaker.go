package street_match

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/places"
)

// chooseStreet returns the street, of the same-named candidates a name lookup found, that
// the address is on, or the best guess among them; nil when none is left.
//
//  1. Settlement named by the register ("Sat X", "Loc. X", "Sectorul 2"): the streets
//     running through it win. Otherwise only a street that comes close to it is accepted
//     (see maxVillageReachMeters); a same-named street elsewhere in the UAT is never taken
//     for it. When the register names only the town, the whole UAT is searched.
//  2. Type: the register's type wins (Aleea X over Strada X). Otherwise the main streets
//     win over the small ones named after them (Bulevardul Timișoara over Intrarea
//     Timișoara); most register addresses carry no type at all. The settlement comes
//     first: the register's type is often wrong ("Str." for a Bulevardul).
//  3. Of several left (Bulevardul and Splaiul Unirii), the first in rank (see rankStreets)
//     on which the address itself is found is the street (see StreetQuery.FoundOnStreet).
//     When it is found on none, the first in rank is the street: clearly the one the
//     register means (see clearlyFirst), or else as a guess.
func chooseStreet(streetQuery *StreetQuery, candidateStreets []*places.Street, lookupName string) *MatchedStreet {
	if streetQuery.Settlement != nil && !streetQuery.ImpliedSettlement {
		if streetsInSettlement := filterStreets(candidateStreets, func(street *places.Street) bool { return street.In(streetQuery.Settlement) != nil }); len(streetsInSettlement) > 0 {
			candidateStreets = streetsInSettlement
		} else {
			candidateStreets = filterStreets(candidateStreets, func(street *places.Street) bool { return reaches(street, streetQuery.Settlement) })
		}
	}

	registerType := streetQuery.RegisterAddress.Street.Type
	if registerType != "" && slices.ContainsFunc(candidateStreets, func(street *places.Street) bool { return street.Type == registerType }) {
		candidateStreets = filterStreets(candidateStreets, func(street *places.Street) bool { return street.Type == registerType || street.Type == "" })
	} else if mainStreets := filterStreets(candidateStreets, func(street *places.Street) bool { return !address.IsSecondaryType(street.Type) }); len(mainStreets) > 0 {
		candidateStreets = mainStreets
	}

	switch len(candidateStreets) {
	case 0:
		return nil
	case 1:
		return newMatchedStreet(streetQuery, candidateStreets[0], lookupName)
	}
	rankedStreets := rankStreets(streetQuery, candidateStreets)
	for i, street := range rankedStreets {
		matchedStreet := newMatchedStreet(streetQuery, street, lookupName)
		matchedStreet.namesakeRank = fmt.Sprintf("street %d of %d of that name", i+1, len(rankedStreets))
		if streetQuery.FoundOnStreet(matchedStreet) {
			return matchedStreet
		}
	}
	matchedStreet := newMatchedStreet(streetQuery, rankedStreets[0], lookupName)
	if !clearlyFirst(streetQuery, rankedStreets) {
		// Nothing tells the streets apart: the first of the ranking is the best guess.
		matchedStreet.namesakeRank = fmt.Sprintf("a guess, street 1 of %d of that name", len(rankedStreets))
	}
	return matchedStreet
}

// clearlyFirst reports whether the first of ranked same-named streets is the one the
// register means, without the address found on any: the rest of the address points to it
// more than to the second (see evidence); it is mapped dominantStreetFactor times more
// extensively than the second (Calea Aurel Vlaicu next to a short Strada Aurel Vlaicu); or
// every other touches it, as one street mapped in pieces of different types (Mangalia's
// Bulevardul 1 Decembrie 1918 and the lanes off it, mapped as Strada 1 Decembrie 1918).
func clearlyFirst(streetQuery *StreetQuery, rankedStreets []*places.Street) bool {
	firstStreet, secondStreet := rankedStreets[0], rankedStreets[1]
	return evidence(streetQuery, firstStreet) > evidence(streetQuery, secondStreet) ||
		streetSize(firstStreet) >= dominantStreetFactor*streetSize(secondStreet) ||
		!slices.ContainsFunc(rankedStreets[1:], func(otherStreet *places.Street) bool { return !streetsTouch(firstStreet, otherStreet) })
}

// rankStreets orders same-named streets: first by what the rest of the address points to
// (see evidence), then the more extensively mapped, the artery before its namesakes (Calea
// Călărași before a short Strada Călărași), then by name and place, so that every run
// ranks them alike.
func rankStreets(streetQuery *StreetQuery, candidateStreets []*places.Street) []*places.Street {
	evidenceScores := make(map[*places.Street]int, len(candidateStreets))
	for _, street := range candidateStreets {
		evidenceScores[street] = evidence(streetQuery, street)
	}
	rankedStreets := slices.Clone(candidateStreets)
	slices.SortFunc(rankedStreets, func(firstStreet, secondStreet *places.Street) int {
		return cmp.Or(
			cmp.Compare(evidenceScores[secondStreet], evidenceScores[firstStreet]),
			cmp.Compare(streetSize(secondStreet), streetSize(firstStreet)),
			strings.Compare(firstStreet.OSMName, secondStreet.OSMName),
			cmp.Compare(firstStreet.Anchor.Lat, secondStreet.Anchor.Lat),
			cmp.Compare(firstStreet.Anchor.Lon, secondStreet.Anchor.Lon),
		)
	})
	return rankedStreets
}

// evidence scores how strongly the rest of the address points to a street, each clue
// outweighing all those after it: the register's house number on it; a block named like
// the register's next to it; addresses OSM tags with the register's postal code next to
// it; and, when the register names only the town ("Municipiul X"), the street running
// through the town itself rather than one of its component villages.
func evidence(streetQuery *StreetQuery, street *places.Street) int {
	evidenceScore := 0
	if numberKey := streetQuery.RegisterAddress.Number.Key; numberKey != "" && len(street.Houses.Exact(numberKey)) > 0 {
		evidenceScore += 8
	}
	if blockKey := streetQuery.RegisterAddress.BlockKey; blockKey != "" && comesNear(streetQuery.UAT.BlocksNamed(blockKey), street, MaxBlockToStreetMeters) {
		evidenceScore += 4
	}
	if postcode := streetQuery.RegisterAddress.Postcode; postcode != "" && comesNear(streetQuery.UAT.PostcodePoints(postcode), street, maxPostcodeToStreetMeters) {
		evidenceScore += 2
	}
	if streetQuery.ImpliedSettlement && street.In(streetQuery.Settlement) != nil {
		evidenceScore++
	}
	return evidenceScore
}

// reaches reports whether a street that does not run through settlement comes close
// enough to it to be the one the register means.
func reaches(street *places.Street, settlement *places.Settlement) bool {
	reachMeters := maxVillageReachMeters
	if settlement.Outlined() {
		reachMeters = maxOutlineReachMeters
	}
	return settlement.DistanceMeters(street.Anchor) <= reachMeters
}

// streetSize is how extensively a street is mapped: its ways and houses.
func streetSize(street *places.Street) int { return len(street.Lines) + len(street.Houses.Sorted()) }

// streetsTouch reports whether two streets come within maxTouchingStreetMeters of each other: a
// point of one (a vertex of its ways, or a house) near a way or a house of the other.
func streetsTouch(firstStreet, secondStreet *places.Street) bool {
	pointNearStreet := func(point geo.Point, street *places.Street) bool {
		if _, distanceMeters, ok := geo.NearestOnLines(point, street.Lines); ok && distanceMeters <= maxTouchingStreetMeters {
			return true
		}
		return slices.ContainsFunc(street.Houses.Sorted(), func(house places.House) bool {
			return geo.DistanceMeters(point, house.Point) <= maxTouchingStreetMeters
		})
	}
	return slices.ContainsFunc(streetPoints(secondStreet), func(point geo.Point) bool { return pointNearStreet(point, firstStreet) }) ||
		slices.ContainsFunc(streetPoints(firstStreet), func(point geo.Point) bool { return pointNearStreet(point, secondStreet) })
}

// streetPoints returns the vertices of a street's ways and its houses.
func streetPoints(street *places.Street) []geo.Point {
	var points []geo.Point
	for _, streetLine := range street.Lines {
		points = append(points, streetLine...)
	}
	for _, house := range street.Houses.Sorted() {
		points = append(points, house.Point)
	}
	return points
}

// comesNear reports whether any of the points lies within meters of the street.
func comesNear(points []geo.Point, street *places.Street, maxMeters float64) bool {
	for _, point := range points {
		if _, distanceMeters, ok := geo.NearestOnLines(point, street.Lines); ok && distanceMeters <= maxMeters {
			return true
		}
	}
	return false
}

func filterStreets(streets []*places.Street, keep func(*places.Street) bool) []*places.Street {
	var keptStreets []*places.Street
	for _, street := range streets {
		if keep(street) {
			keptStreets = append(keptStreets, street)
		}
	}
	return keptStreets
}

// Package street_match finds the OSM street a register address is on, within the address's
// administrative unit: it compares the register's street name with OSM's (names.go),
// narrows same-named streets down by settlement and street type, and ranks those left by
// the rest of the address (tiebreaker.go).
package street_match

import (
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/places"
)

// Tuning. Every threshold of the street lookup is here.
const (
	// A block named like the company's block must be this close to its street, and an
	// address tagged with the company's postal code to tell same-named streets apart.
	MaxBlockToStreetMeters    = 250.0
	maxPostcodeToStreetMeters = 100.0
	// Same-named streets this close are one street mapped in pieces (Bulevardul Brăilei
	// going on as Strada Brăilei), which the address need not tell apart.
	maxTouchingStreetMeters = 50.0
	// A street of another settlement is accepted for the settlement the register names
	// when it is this close to it: to its centre when OSM maps it only as a point (and
	// settles the border between such villages by distance), to its outline otherwise (a
	// street along the border of a sector or an outlined village).
	maxVillageReachMeters = 2500.0
	maxOutlineReachMeters = 150.0
	// Of several same-named streets, one mapped this many times more extensively than the
	// next is the one the register means when the address is found on neither.
	dominantStreetFactor = 5
	// A name of this many words that is a letter away from an OSM street's, a person's name
	// mostly, is taken for it even when the address is not found on it (JEAN JAUREZ /
	// Strada Jean Jaures); a single word a letter away is often another word (Prutului,
	// Prunului; Cercului, Cerului).
	minGuessedLetterInsideWords = 2
)

// StreetQuery is the address whose street is looked up, with its locality already resolved.
type StreetQuery struct {
	RegisterAddress address.Address
	UAT             *places.UAT
	Settlement      *places.Settlement // nil when the register does not name a known settlement
	// ImpliedSettlement is set when the register names only a town ("Municipiul X") and
	// Settlement is the town itself: the street may lie anywhere in the UAT.
	ImpliedSettlement bool
	// FoundOnStreet reports whether the address itself is found on a street: its house, its block,
	// or a place between or next to its neighbouring numbers. It decides between namesakes
	// (see chooseStreet), and which streets the loosest lookup finds (see nameLookups).
	FoundOnStreet func(*MatchedStreet) bool
}

// MatchedStreet is the OSM street an address is on.
type MatchedStreet struct {
	Street *places.Street
	// Section is where house numbers are searched: the stretch inside the company's
	// village for communes, whose villages restart the numbering; the whole street in
	// towns and Bucharest, where numbering runs on across neighbourhoods and sectors.
	Section      *places.Section
	lookupName   string // which name comparison found it, see nameLookups
	namesakeRank string // for a street tried in turn among its namesakes, which one it was
}

// HowMatched says how the street was found, for the report.
func (matchedStreet *MatchedStreet) HowMatched() string {
	if matchedStreet.namesakeRank == "" {
		return matchedStreet.lookupName + " match"
	}
	return matchedStreet.lookupName + " match, " + matchedStreet.namesakeRank
}

// newMatchedStreet searches house numbers along the whole street in towns, and along the
// stretch inside the register's village in a commune, whose villages restart the numbering.
func newMatchedStreet(streetQuery *StreetQuery, street *places.Street, lookupName string) *MatchedStreet {
	matchedStreet := &MatchedStreet{Street: street, Section: &street.Section, lookupName: lookupName}
	if streetQuery.UAT.Kind == address.Comuna && streetQuery.Settlement != nil {
		if settlementSection := street.In(streetQuery.Settlement); settlementSection != nil {
			matchedStreet.Section = settlementSection
		}
	}
	return matchedStreet
}

// FindStreet finds the OSM street of the address. streetNameFound reports whether any
// street of that name was found, even when it could not be narrowed down to one.
func FindStreet(streetQuery *StreetQuery) (matchedStreet *MatchedStreet, streetNameFound bool) {
	if streetKey := streetQuery.RegisterAddress.Street.NameKey; streetKey == streetQuery.UAT.NameKey || streetQuery.Settlement != nil && streetKey == streetQuery.Settlement.NameKey {
		// The register often writes the village as the street; only a street of exactly
		// that name may match it.
		return findStreetBy(streetQuery, nameLookups[0])
	}
	for _, lookup := range nameLookups {
		if matchedStreet, streetNameFound = findStreetBy(streetQuery, lookup); streetNameFound {
			return matchedStreet, streetNameFound
		}
	}
	return nil, false
}

// findStreetBy matches the address's street by one lookup; streetNameFound reports
// whether the lookup decides, found or not (see FindStreet).
func findStreetBy(streetQuery *StreetQuery, lookup nameLookup) (matchedStreet *MatchedStreet, streetNameFound bool) {
	candidateStreets := lookup.findStreets(streetQuery)
	if len(candidateStreets) == 0 {
		return nil, false
	}
	return chooseStreet(streetQuery, candidateStreets, lookup.lookupName), true
}

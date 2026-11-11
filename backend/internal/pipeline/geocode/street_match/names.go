package street_match

import (
	"slices"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/places"
)

// nameLookup compares the register's street name with OSM names one way.
type nameLookup struct {
	lookupName  string
	findStreets func(streetQuery *StreetQuery) []*places.Street
}

// byName is a lookup that needs only the register's normalized name.
func byName(findByKey func(uat *places.UAT, nameKey string) []*places.Street) func(*StreetQuery) []*places.Street {
	return func(streetQuery *StreetQuery) []*places.Street {
		return findByKey(streetQuery.UAT, streetQuery.RegisterAddress.Street.NameKey)
	}
}

// oneFormApart is the lookup of names that differ from the register's by one form.
func oneFormApart(nameForm places.NameForm) func(*StreetQuery) []*places.Street {
	return byName(func(uat *places.UAT, nameKey string) []*places.Street {
		return uat.StreetsOneFormApart(nameForm, nameKey)
	})
}

// nameLookups compare the register's street name with OSM names, strictest first. The
// first lookup that finds candidates decides: if they cannot be narrowed down to one
// street, the address is not matched by street at all rather than by a looser lookup.
var nameLookups = []nameLookup{
	// Same normalized name: types, titles and diacritics already ignored.
	{"name", byName((*places.UAT).StreetsNamed)},
	// Same name in the pre-1993 spelling or with a doubled letter: CÎMPULUI / Câmpului.
	{"spelling", byName(func(uat *places.UAT, nameKey string) []*places.Street {
		return uat.StreetsFolded(address.Fold(nameKey))
	})},
	// "e" for "i" in a long word on one side: NICHITA / Strada Ioan Nechita.
	{"e for i", oneFormApart(places.EForI)},
	// The "i" between a vowel and "e" left out on one side, as the old spelling did:
	// CIMITIRUL EVREESC / Aleea Cimitirul Evreiesc.
	{"glide i", oneFormApart(places.GlideI)},
	// Connective words left out on one side: REVOLUŢIEI 1989 / Revoluției din 1989.
	{"connectives", oneFormApart(places.Connectives)},
	// The same words in another order: the surname written first, by the register or by
	// OSM (LAZĂR GHEORGHE / Gheorghe Lazăr), the first names in another order too (MIREA
	// MIOARA LUIZA / Aleea Luiza Mioara Mirea).
	{"word order", func(streetQuery *StreetQuery) []*places.Street {
		uat, registerStreet := streetQuery.UAT, streetQuery.RegisterAddress.Street
		var candidateStreets []*places.Street
		for _, registerWord := range registerStreet.NameWords {
			for _, candidateStreet := range uat.StreetsEndingWith(registerWord) {
				if !slices.Contains(candidateStreets, candidateStreet) && address.SameWords(registerStreet.NameWords, candidateStreet.NameWords) {
					candidateStreets = append(candidateStreets, candidateStreet)
				}
			}
		}
		return candidateStreets
	}},
	// Abbreviated first names: AL. I. CUZA / Alexandru Ioan Cuza.
	{"initials", func(streetQuery *StreetQuery) []*places.Street {
		uat, registerStreet := streetQuery.UAT, streetQuery.RegisterAddress.Street
		return filterStreets(uat.StreetsEndingWith(registerStreet.NameWords[len(registerStreet.NameWords)-1]), func(candidateStreet *places.Street) bool {
			return address.InitialsMatch(registerStreet.NameWords, candidateStreet.NameWords)
		})
	}},
	// The surname written first, by the register or by OSM, initials compared as above:
	// ALEXANDRU XENOPOL / Xenopol D. Alexandru. After the same words, so that a letter
	// naming a street is not taken for an initial (M FERME is Ferme M, not Ferme A).
	{"surname first, initials", func(streetQuery *StreetQuery) []*places.Street {
		uat, registerStreet := streetQuery.UAT, streetQuery.RegisterAddress.Street
		return filterStreets(surnameFirstCandidates(uat, registerStreet.NameWords), func(candidateStreet *places.Street) bool {
			return address.SurnameFirstMatch(registerStreet.NameWords, candidateStreet.NameWords)
		})
	}},
	// First or middle names left out by the register (BALCESCU / Nicolae Bălcescu, JEAN
	// STERIADI / Jean Alexandru Steriadi), or by OSM (ION CREANGĂ / Strada Creangă).
	{"surname", func(streetQuery *StreetQuery) []*places.Street {
		uat, registerStreet := streetQuery.UAT, streetQuery.RegisterAddress.Street
		return filterStreets(uat.StreetsEndingWith(registerStreet.NameWords[len(registerStreet.NameWords)-1]), func(candidateStreet *places.Street) bool {
			return address.SurnameMatch(registerStreet.NameWords, registerStreet.Titled, candidateStreet.NameWords, candidateStreet.Titled)
		})
	}},
	// A word in the genitive on one side only: CĂLĂRAȘI / Calea Călărașilor, RAHOVA /
	// Strada Rahovei.
	{"genitive", oneFormApart(places.Genitive)},
	// A letter added or dropped at the end of a word: DIMITRIE POMPEI / Dimitrie Pompeiu,
	// MIHAIL EMINESCU / Mihai Eminescu. It must not take an address another lookup
	// matches (BREZOIANU is Ion Brezoianu, not Brezoi).
	{"letter at the end", oneFormApart(places.LetterAtEnd)},
	// Two of the differences above, one on each side: CENTURII / Șoseaua de Centură (the
	// register's genitive, OSM's connective). The loosest comparison of current names, so
	// it comes after the others.
	{"two forms", byName((*places.UAT).StreetsTwoFormsApart)},
	// A name OSM keeps as the street's former or alternative one: GRĂNICERILOR /
	// Bulevardul Regele Ferdinand (old_name Strada Grănicerilor) in Baia Mare. After every
	// comparison with the current names, so that a street that carries a name now wins over
	// one that used to.
	{"other name", byName((*places.UAT).StreetsAlsoNamed)},
	// The register's name without its notes in parentheses: PELBARTUS (DE TIMISOARA) /
	// Strada Pelbartus.
	{"without the note", func(streetQuery *StreetQuery) []*places.Street {
		uat, registerStreet := streetQuery.UAT, streetQuery.RegisterAddress.Street
		if registerStreet.UnnotedKey == "" {
			return nil
		}
		return append(slices.Clone(uat.StreetsNamed(registerStreet.UnnotedKey)), uat.StreetsAlsoNamed(registerStreet.UnnotedKey)...)
	}},
	// OSM writes a Hungarian name surname first (KOVARI / Strada Kővári László).
	{"surname first", func(streetQuery *StreetQuery) []*places.Street {
		uat, registerStreet := streetQuery.UAT, streetQuery.RegisterAddress.Street
		return filterStreets(uat.StreetsStartingWith(registerStreet.NameWords[len(registerStreet.NameWords)-1]), func(candidateStreet *places.Street) bool {
			return address.SurnameFirstNameMatch(registerStreet.NameWords, registerStreet.Titled, candidateStreet.NameWords)
		})
	}},
	// A letter added, dropped or changed inside a long word: NEGEL / Strada Niegel, MARIN
	// COLCIU / Strada Marin Calciu. So loose that, when the register's street is missing
	// from OSM, it finds another street of a similar name instead: for a name of fewer than
	// minGuessedLetterInsideWords words it only finds streets the address itself is on (see
	// StreetQuery.FoundOnStreet), and it comes last.
	{"letter inside", func(streetQuery *StreetQuery) []*places.Street {
		nameKey := streetQuery.RegisterAddress.Street.NameKey
		candidateStreets := streetQuery.UAT.StreetsOneLetterInside(nameKey)
		if foundOn := filterStreets(candidateStreets, func(candidateStreet *places.Street) bool {
			return streetQuery.FoundOnStreet(newMatchedStreet(streetQuery, candidateStreet, ""))
		}); len(foundOn) > 0 || len(streetQuery.RegisterAddress.Street.NameWords) < minGuessedLetterInsideWords {
			return foundOn
		}
		return candidateStreets
	}},
}

// surnameFirstCandidates returns the streets that may be name written with its surname
// moved: those ending with its first word (the register wrote the surname first) or
// starting with its last (OSM did).
func surnameFirstCandidates(uat *places.UAT, registerTokens []string) []*places.Street {
	candidateStreets := uat.StreetsEndingWith(registerTokens[0])
	for _, candidateStreet := range uat.StreetsStartingWith(registerTokens[len(registerTokens)-1]) {
		if !slices.Contains(candidateStreets, candidateStreet) {
			candidateStreets = append(slices.Clip(candidateStreets), candidateStreet)
		}
	}
	return candidateStreets
}

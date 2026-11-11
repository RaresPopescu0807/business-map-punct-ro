package places

import (
	"slices"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
)

// streetIndex files a UAT's streets under each key the name lookups compare: the name key
// itself, its folded spelling and NameForms, the streets' other names, and their first and
// last words.
type streetIndex struct {
	byName       multimap[*Street]                // by name key
	byFoldedName multimap[*Street]                // by address.Fold(name key)
	byForm       [nameFormCount]multimap[*Street] // by each NameForm of the name key
	byOtherName  multimap[*Street]                // by the name key of each other name
	byFirstWord  multimap[*Street]                // by first name word
	byLastWord   multimap[*Street]                // by last name word
}

func (streetIndex *streetIndex) StreetsNamed(nameKey string) []*Street {
	return streetIndex.byName[nameKey]
}
func (streetIndex *streetIndex) StreetsFolded(foldedKey string) []*Street {
	return streetIndex.byFoldedName[foldedKey]
}
func (streetIndex *streetIndex) StreetsEndingWith(lastWord string) []*Street {
	return streetIndex.byLastWord[lastWord]
}
func (streetIndex *streetIndex) StreetsStartingWith(firstWord string) []*Street {
	return streetIndex.byFirstWord[firstWord]
}

// StreetsAlsoNamed returns the streets OSM also knows by the name key, mostly their name
// before a renaming (see osm.StreetWay.OtherNames).
func (streetIndex *streetIndex) StreetsAlsoNamed(nameKey string) []*Street {
	return streetIndex.byOtherName[nameKey]
}

// StreetsOneLetterInside returns the streets whose name key differs from nameKey by a letter
// added, dropped or changed inside a long word (see address.OneLetterInside). It compares nameKey with
// every street name of the UAT rather than an index of such forms, which would hold every
// long word once per letter; it is the last comparison, made for few addresses.
func (streetIndex *streetIndex) StreetsOneLetterInside(nameKey string) []*Street {
	var streets []*Street
	for streetKey, namedStreets := range streetIndex.byName {
		if address.OneLetterInside(nameKey, streetKey) {
			streets = append(streets, namedStreets...)
		}
	}
	return streets
}

// NameForm is a way registers and OSM write one street name differently, which the index
// derives from name keys (see address.NormalizeName).
type NameForm int

const (
	Genitive    NameForm = iota // a word in the genitive (address.Nominative)
	LetterAtEnd                 // a letter added or dropped at the end of a word (address.DropLastLetter)
	Connectives                 // connective words left out (address.WithoutConnectives)
	EForI                       // "e" for "i" in a long word (address.EForI)
	GlideI                      // the "i" between a vowel and "e" left out (address.WithoutGlideI)
	nameFormCount
)

var nameFormsOf = [nameFormCount]func(nameKey string) []string{
	Genitive:    address.Nominative,
	LetterAtEnd: address.DropLastLetter,
	Connectives: address.WithoutConnectives,
	EForI:       address.EForI,
	GlideI:      address.WithoutGlideI,
}

// StreetsTwoFormsApart returns the streets whose name key and nameKey turn into the same name
// by two different forms, one on each side: CENTURII (Centura, see Genitive) / Șoseaua de
// Centură (Centura, see Connectives). A letter at the end is not one of them: with another
// form it reaches names that differ in more than spelling (ROMANA, Strada Românului).
func (streetIndex *streetIndex) StreetsTwoFormsApart(nameKey string) []*Street {
	var streets []*Street
	for nameForm := range nameFormCount {
		if nameForm == LetterAtEnd {
			continue
		}
		for _, formKey := range nameFormsOf[nameForm](nameKey) {
			for otherForm := range nameFormCount {
				if otherForm != nameForm && otherForm != LetterAtEnd {
					streets = append(streets, streetIndex.byForm[otherForm][formKey]...)
				}
			}
		}
	}
	return unique(streets)
}

// StreetsOneFormApart returns the streets whose name key turns into nameKey by nameForm, or
// nameKey into theirs: Călărașilor / CĂLĂRAȘI and Călărași / CĂLĂRAȘILOR alike.
func (streetIndex *streetIndex) StreetsOneFormApart(nameForm NameForm, nameKey string) []*Street {
	streets := slices.Clone(streetIndex.byForm[nameForm][nameKey]) // the OSM name turns into the register's
	for _, formKey := range nameFormsOf[nameForm](nameKey) {
		streets = append(streets, streetIndex.byName[formKey]...) // the register's turns into the OSM name
	}
	return unique(streets)
}

// unique drops the repeats of each street, keeping its first place.
func unique(streets []*Street) []*Street {
	seen := map[*Street]bool{}
	return slices.DeleteFunc(streets, func(street *Street) bool {
		duplicate := seen[street]
		seen[street] = true
		return duplicate
	})
}

// addStreets files the streets of one name key under each of its keys.
func (streetIndex *streetIndex) addStreets(nameKey string, streets []*Street) {
	foldedKey := address.Fold(nameKey)
	var formKeysByForm [nameFormCount][]string
	for nameForm := range nameFormCount {
		formKeysByForm[nameForm] = nameFormsOf[nameForm](nameKey)
	}
	for _, street := range streets {
		streetIndex.byName.add(nameKey, street)
		streetIndex.byFoldedName.add(foldedKey, street)
		for nameForm, formKeys := range formKeysByForm {
			for _, formKey := range formKeys {
				streetIndex.byForm[nameForm].add(formKey, street)
			}
		}
		for _, otherNameKey := range street.otherNameKeys {
			streetIndex.byOtherName.add(otherNameKey, street)
		}
		streetIndex.byLastWord.add(street.NameWords[len(street.NameWords)-1], street)
		streetIndex.byFirstWord.add(street.NameWords[0], street)
	}
}

package places

import "github.com/RaresPopescu0807/business-map-punct-ro/internal/address"

// multimap files values under string keys, several under one. The zero value is an empty
// multimap that add fills.
type multimap[T any] map[string][]T

func (byKey *multimap[T]) add(key string, value T) {
	if *byKey == nil {
		*byKey = multimap[T]{}
	}
	(*byKey)[key] = append((*byKey)[key], value)
}

// countyNameIndex indexes values by county and normalized name. Lookups fall back to the folded
// spelling (see address.Fold) when no name matches exactly.
type countyNameIndex[T any] struct {
	byExactName, byFoldedName multimap[T]
}

func (nameIndex *countyNameIndex[T]) add(countyKey, nameKey string, value T) {
	nameIndex.byExactName.add(countyKey+"|"+nameKey, value)
	nameIndex.byFoldedName.add(countyKey+"|"+address.Fold(nameKey), value)
}

func (nameIndex *countyNameIndex[T]) get(countyKey, nameKey string) []T {
	if exactMatches := nameIndex.byExactName[countyKey+"|"+nameKey]; len(exactMatches) > 0 {
		return exactMatches
	}
	return nameIndex.byFoldedName[countyKey+"|"+address.Fold(nameKey)]
}

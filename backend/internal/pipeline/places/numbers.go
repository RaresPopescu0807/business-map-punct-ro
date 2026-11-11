package places

import (
	"slices"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
)

// HouseNumbers are the numbered houses of a street, or of a village without street names.
type HouseNumbers struct {
	pointsByNumberKey multimap[geo.Point] // by number key; usually one point per key
	sortedHouses      []House             // by value
}

type House struct {
	NumberValue int
	NumberKey   string
	Point       geo.Point
}

func (houseNumbers *HouseNumbers) add(houseNumber address.Number, point geo.Point) {
	houseNumbers.pointsByNumberKey.add(houseNumber.Key, point)
	houseNumbers.sortedHouses = append(houseNumbers.sortedHouses, House{NumberValue: houseNumber.Value, NumberKey: houseNumber.Key, Point: point})
}

func (houseNumbers *HouseNumbers) merge(otherNumbers HouseNumbers) {
	for _, house := range otherNumbers.sortedHouses {
		houseNumbers.add(address.Number{Key: house.NumberKey, Value: house.NumberValue}, house.Point)
	}
}

func (houseNumbers *HouseNumbers) sort() {
	slices.SortStableFunc(houseNumbers.sortedHouses, func(first, second House) int { return first.NumberValue - second.NumberValue })
}

// Exact returns the points tagged with exactly this number key.
func (houseNumbers *HouseNumbers) Exact(numberKey string) []geo.Point {
	return houseNumbers.pointsByNumberKey[numberKey]
}

// Sorted returns all houses ordered by number.
func (houseNumbers *HouseNumbers) Sorted() []House { return houseNumbers.sortedHouses }

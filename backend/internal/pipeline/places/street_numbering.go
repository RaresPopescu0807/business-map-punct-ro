package places

import (
	"cmp"
	"slices"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
)

// While the index is built, each street gets the line its house numbers run along and the
// way they grow on it (Street.NumberingLine, Street.NumberingDirection), which the geocoder
// places a house number OSM does not have by.

// longestJoinedLine joins the lines that share an end, and returns the longest line it gets.
func longestJoinedLine(lines [][]geo.Point) []geo.Point {
	joinedLines := slices.Clone(lines)
	for i := 0; i < len(joinedLines); i++ {
		for j := i + 1; j < len(joinedLines); j++ {
			if joinedLine, ok := joinAtSharedEnd(joinedLines[i], joinedLines[j]); ok {
				joinedLines[i] = joinedLine
				joinedLines = slices.Delete(joinedLines, j, j+1)
				j = i // the longer line may now reach lines it did not
			}
		}
	}
	if len(joinedLines) == 0 {
		return nil
	}
	return slices.MaxFunc(joinedLines, func(first, second []geo.Point) int {
		return cmp.Compare(geo.LengthMeters(first), geo.LengthMeters(second))
	})
}

// maxHouseToNumberingLineMeters is how close to the numbering line a house must lie to say
// which way the numbers grow.
const maxHouseToNumberingLineMeters = 100.0

// numberingDirection tells which way the houses' numbers grow along numberingLine: 1 along
// it, -1 against it, 0 when the houses do not say. It is the sign of the covariance of the
// houses' numbers and their positions along the line.
func numberingDirection(numberingLine []geo.Point, houses []House) int {
	var numbers, positions []float64
	for _, house := range houses {
		if _, metersOff, ok := geo.NearestOnLines(house.Point, [][]geo.Point{numberingLine}); ok && metersOff <= maxHouseToNumberingLineMeters {
			numbers, positions = append(numbers, float64(house.NumberValue)), append(positions, geo.AlongMeters(numberingLine, house.Point))
		}
	}
	meanNumber, meanPosition := 0.0, 0.0
	for i := range numbers {
		meanNumber += numbers[i] / float64(len(numbers))
		meanPosition += positions[i] / float64(len(numbers))
	}
	covariance := 0.0
	for i := range numbers {
		covariance += (numbers[i] - meanNumber) * (positions[i] - meanPosition)
	}
	return cmp.Compare(covariance, 0)
}

// joinAtSharedEnd joins two lines that share an end into one, in either direction.
func joinAtSharedEnd(first, second []geo.Point) ([]geo.Point, bool) {
	reversed := slices.Clone(second)
	slices.Reverse(reversed)
	switch {
	case first[len(first)-1] == second[0]:
		return slices.Concat(first, second[1:]), true
	case first[len(first)-1] == second[len(second)-1]:
		return slices.Concat(first, reversed[1:]), true
	case first[0] == second[len(second)-1]:
		return slices.Concat(second, first[1:]), true
	case first[0] == second[0]:
		return slices.Concat(reversed, first[1:]), true
	}
	return nil, false
}

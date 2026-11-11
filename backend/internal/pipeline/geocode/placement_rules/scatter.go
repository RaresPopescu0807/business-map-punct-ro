package placement_rules

import (
	"math"
	"math/rand/v2"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/places"
)

const (
	// maxScatterMeters is how far from the centre of a place without named streets in OSM,
	// or of a named area, the companies placed at it are spread.
	maxScatterMeters = 300.0
	// maxStreetScatterMeters is how far from the centre a point of the settlement's streets
	// may lie: a road outside the settlement's outline is filed under the nearest settlement,
	// and may run far from its houses.
	maxStreetScatterMeters = 1000.0
)

// scatter spreads the companies the centre rules place at one point over the place, so they
// do not pile up there: onto a point of the settlement's named streets, where its houses are,
// within maxStreetScatterMeters of the centre, or else, as for a named area, within
// maxScatterMeters of the centre. The point is chosen by PlacementQuery.ScatterSeed, so a company keeps it from
// one run to the next; one that would leave the UAT stays at the centre.
func scatter(placementQuery *PlacementQuery, centre geo.Point, settlement *places.Settlement) geo.Point {
	random := rand.New(rand.NewPCG(placementQuery.ScatterSeed, 0))
	point, onStreets := geo.Point{}, false
	if settlement != nil {
		point, onStreets = settlement.PointOnStreets(random.Float64())
		onStreets = onStreets && geo.DistanceMeters(point, centre) <= maxStreetScatterMeters
	}
	if !onStreets {
		angle, meters := 2*math.Pi*random.Float64(), maxScatterMeters*math.Sqrt(random.Float64())
		point = geo.Offset(centre, meters*math.Cos(angle), meters*math.Sin(angle))
	}
	if !placementQuery.UAT.Contains(point) {
		return centre
	}
	return point
}

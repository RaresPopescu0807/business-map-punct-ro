package geocode

import (
	"math"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
)

// InterpolateBetweenNumbers interpolates coordinates between two bounding house numbers in a sorted series.
// Returns the interpolated point, lower bound, upper bound, and true if within maxSpan.
func InterpolateBetweenNumbers(series []numberedPoint, targetNum float64, maxSpan float64) (geo.Point, *numberedPoint, *numberedPoint, bool) {
	if len(series) < 2 || targetNum <= 0 {
		return geo.Point{}, nil, nil, false
	}

	var lower, upper *numberedPoint
	for i := range series {
		if series[i].num < targetNum {
			lower = &series[i]
		} else if series[i].num > targetNum && upper == nil {
			upper = &series[i]
			break
		}
	}

	if lower == nil || upper == nil || upper.num <= lower.num {
		return geo.Point{}, nil, nil, false
	}

	span := upper.num - lower.num
	if span > maxSpan {
		return geo.Point{}, nil, nil, false
	}

	ratio := (targetNum - lower.num) / span
	interpolatedPoint := geo.Point{
		Lat: lower.pt.Lat + ratio*(upper.pt.Lat-lower.pt.Lat),
		Lon: lower.pt.Lon + ratio*(upper.pt.Lon-lower.pt.Lon),
	}
	return interpolatedPoint, lower, upper, true
}

// FindNearestNumberPoint locates the nearest numbered point in a series within maxDiff tolerance.
// Returns the closest point, closest house number, difference, and true if found.
func FindNearestNumberPoint(series []numberedPoint, targetNum float64, maxDiff float64) (geo.Point, float64, float64, bool) {
	if len(series) == 0 || targetNum <= 0 {
		return geo.Point{}, 0, 0, false
	}

	var closestPoint geo.Point
	minDiff := math.MaxFloat64
	closestNum := 0.0

	for _, np := range series {
		diff := math.Abs(np.num - targetNum)
		if diff < minDiff {
			minDiff = diff
			closestPoint = np.pt
			closestNum = np.num
		}
	}

	if minDiff <= maxDiff && closestPoint.Lat != 0 {
		return closestPoint, closestNum, minDiff, true
	}
	return geo.Point{}, 0, 0, false
}

// InterpolateAlongStreet calculates proportional coordinate placement along a curved street polyline.
// Returns the calculated point, the normalized ratio along the polyline, maximum house number, and true if valid.
func InterpolateAlongStreet(polyline *StreetPolyline, targetNum float64, onrcMaxNumber float64) (geo.Point, float64, float64, bool) {
	if polyline == nil || len(polyline.Points) < 2 || polyline.Length <= 0 {
		return geo.Point{}, 0, 0, false
	}

	maxNumber := polyline.MaxNum
	if onrcMaxNumber > maxNumber {
		maxNumber = onrcMaxNumber
	}
	if targetNum > maxNumber {
		maxNumber = targetNum
	}
	if maxNumber <= 1 {
		maxNumber = 100
	}

	var ratio float64
	if targetNum > 0 {
		ratio = (targetNum - 1) / (maxNumber - 1)
		if ratio < 0.05 {
			ratio = 0.05
		}
		if ratio > 0.95 {
			ratio = 0.95
		}
	} else {
		ratio = 0.50
	}

	return polyline.InterpolateAtRatio(ratio), ratio, maxNumber, true
}

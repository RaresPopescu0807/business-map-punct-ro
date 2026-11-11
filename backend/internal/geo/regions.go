package geo

import "slices"

// RegionIndex finds which of a set of polygons contain a point. It splits the plane into
// a grid and records, per cell, the polygons that cover the whole cell, which answer in
// constant time, and the polygons whose edges cross the cell, which alone need the full
// point-in-polygon test.
type RegionIndex struct {
	polygons              []*Polygon
	cellSize              float64
	minLat, minLon        float64
	gridRows, gridColumns int
	coveringPolygonIDs    [][]int32 // per cell: polygons covering the whole cell
	candidatePolygonIDs   [][]int32 // per cell: polygons with an edge in the cell
}

func NewRegionIndex(polygons []*Polygon, cellSize float64) *RegionIndex {
	index := &RegionIndex{polygons: polygons, cellSize: cellSize}
	if len(polygons) == 0 {
		return index
	}
	gridBox := emptyBoundingBox
	for _, polygon := range polygons {
		gridBox = gridBox.union(polygon.box)
	}
	index.minLat, index.minLon = gridBox.minLat, gridBox.minLon
	index.gridRows = int((gridBox.maxLat-gridBox.minLat)/cellSize) + 1
	index.gridColumns = int((gridBox.maxLon-gridBox.minLon)/cellSize) + 1
	index.coveringPolygonIDs = make([][]int32, index.gridRows*index.gridColumns)
	index.candidatePolygonIDs = make([][]int32, index.gridRows*index.gridColumns)
	for polygonID, polygon := range polygons {
		index.addEdgeCells(int32(polygonID), polygon)
		index.addInsideCells(int32(polygonID), polygon)
	}
	return index
}

// addEdgeCells records polygonID as a candidate in every cell an edge's bounding box
// touches.
func (index *RegionIndex) addEdgeCells(polygonID int32, polygon *Polygon) {
	for _, ring := range polygon.rings {
		for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
			lowerRow, lowerColumn := index.gridPosition(Point{Lat: min(ring[i].Lat, ring[j].Lat), Lon: min(ring[i].Lon, ring[j].Lon)})
			upperRow, upperColumn := index.gridPosition(Point{Lat: max(ring[i].Lat, ring[j].Lat), Lon: max(ring[i].Lon, ring[j].Lon)})
			for row := lowerRow; row <= upperRow; row++ {
				for column := lowerColumn; column <= upperColumn; column++ {
					cellIndex := row*index.gridColumns + column
					if candidateCount := len(index.candidatePolygonIDs[cellIndex]); candidateCount == 0 || index.candidatePolygonIDs[cellIndex][candidateCount-1] != polygonID {
						index.candidatePolygonIDs[cellIndex] = append(index.candidatePolygonIDs[cellIndex], polygonID)
					}
				}
			}
		}
	}
}

// addInsideCells records polygonID in the cells it covers whole, after addEdgeCells has
// recorded its edges. A cell that none of the polygon's edges cross is either wholly inside it or wholly outside; its centre tells
// which. Each row of the polygon's bounding box is swept along the parallel through the
// cell centres.
func (index *RegionIndex) addInsideCells(polygonID int32, polygon *Polygon) {
	lowerRow, lowerColumn := index.gridPosition(Point{Lat: polygon.box.minLat, Lon: polygon.box.minLon})
	upperRow, upperColumn := index.gridPosition(Point{Lat: polygon.box.maxLat, Lon: polygon.box.maxLon})
	for row := lowerRow; row <= upperRow; row++ {
		rowCrossingLons := polygon.crossingLons(index.minLat + (float64(row)+0.5)*index.cellSize)
		slices.Sort(rowCrossingLons)
		crossingsPassed := 0
		for column := lowerColumn; column <= upperColumn; column++ {
			cellCentreLon := index.minLon + (float64(column)+0.5)*index.cellSize
			for crossingsPassed < len(rowCrossingLons) && rowCrossingLons[crossingsPassed] < cellCentreLon {
				crossingsPassed++
			}
			if cellIndex := row*index.gridColumns + column; crossingsPassed%2 == 1 && !slices.Contains(index.candidatePolygonIDs[cellIndex], polygonID) {
				index.coveringPolygonIDs[cellIndex] = append(index.coveringPolygonIDs[cellIndex], polygonID)
			}
		}
	}
}

// Locate returns the index of a polygon containing point, or -1. For polygons that do not
// overlap, such as administrative units, it is the polygon containing point.
func (index *RegionIndex) Locate(point Point) int {
	cellIndex, ok := index.cellIndexOf(point)
	if !ok {
		return -1
	}
	if len(index.coveringPolygonIDs[cellIndex]) > 0 {
		return int(index.coveringPolygonIDs[cellIndex][0])
	}
	for _, polygonID := range index.candidatePolygonIDs[cellIndex] {
		if index.polygons[polygonID].Contains(point) {
			return int(polygonID)
		}
	}
	return -1
}

// LocateAll returns the indexes of all polygons containing point.
func (index *RegionIndex) LocateAll(point Point) []int {
	cellIndex, ok := index.cellIndexOf(point)
	if !ok {
		return nil
	}
	var polygonIDs []int
	for _, polygonID := range index.coveringPolygonIDs[cellIndex] {
		polygonIDs = append(polygonIDs, int(polygonID))
	}
	for _, polygonID := range index.candidatePolygonIDs[cellIndex] {
		if index.polygons[polygonID].Contains(point) {
			polygonIDs = append(polygonIDs, int(polygonID))
		}
	}
	return polygonIDs
}

func (index *RegionIndex) cellIndexOf(point Point) (int, bool) {
	row, column := index.gridPosition(point)
	if index.gridRows == 0 || point.Lat < index.minLat || point.Lon < index.minLon || row >= index.gridRows || column >= index.gridColumns {
		return 0, false
	}
	return row*index.gridColumns + column, true
}

func (index *RegionIndex) gridPosition(point Point) (row, column int) {
	return int((point.Lat - index.minLat) / index.cellSize), int((point.Lon - index.minLon) / index.cellSize)
}

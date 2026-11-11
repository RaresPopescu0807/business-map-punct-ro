package osm

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/qedus/osmpbf"
)

// scanPBF decodes every entity of the file and passes it to visit.
func scanPBF(pbfPath string, visit func(any)) error {
	pbfFile, err := os.Open(pbfPath)
	if err != nil {
		return err
	}
	defer pbfFile.Close()

	decoder := osmpbf.NewDecoder(pbfFile)
	if err := decoder.Start(runtime.GOMAXPROCS(0)); err != nil {
		return fmt.Errorf("decode %s: %w", pbfPath, err)
	}
	for {
		entity, err := decoder.Decode()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("decode %s: %w", pbfPath, err)
		}
		visit(entity)
	}
}

// assembleRings joins boundary ways end to end into closed rings. Chains that cannot be
// closed are dropped rather than closed with a straight line, which would cut through
// neighbouring areas.
func assembleRings(wayIDs []int64, wayNodeIDs map[int64][]int64, nodePoints map[int64]geo.Point) [][]geo.Point {
	var nodeChains [][]int64
	for _, wayID := range wayIDs {
		if wayNodes := wayNodeIDs[wayID]; len(wayNodes) >= 2 {
			nodeChains = append(nodeChains, wayNodes)
		}
	}

	var rings [][]geo.Point
	for len(nodeChains) > 0 {
		ringNodeIDs := slices.Clone(nodeChains[0])
		nodeChains = nodeChains[1:]
		for ringNodeIDs[0] != ringNodeIDs[len(ringNodeIDs)-1] {
			chainIndex, joinedRing := joinNext(ringNodeIDs, nodeChains)
			if chainIndex < 0 {
				break
			}
			ringNodeIDs = joinedRing
			nodeChains = slices.Delete(nodeChains, chainIndex, chainIndex+1)
		}
		if !closedRing(ringNodeIDs) {
			continue
		}
		ringPoints := make([]geo.Point, 0, len(ringNodeIDs))
		for _, nodeID := range ringNodeIDs {
			point, ok := nodePoints[nodeID]
			if !ok || (point == geo.Point{}) {
				ringPoints = nil
				break
			}
			ringPoints = append(ringPoints, point)
		}
		if ringPoints == nil {
			continue
		}
		rings = append(rings, ringPoints)
	}
	return rings
}

// closedRing reports whether the nodes close a ring: they end where they start, around at
// least three corners.
func closedRing(nodeIDs []int64) bool {
	return len(nodeIDs) >= 4 && nodeIDs[0] == nodeIDs[len(nodeIDs)-1]
}

// joinNext finds a chain sharing an end node with ringNodeIDs and returns its index and the
// joined ring, or -1 when none does.
func joinNext(ringNodeIDs []int64, nodeChains [][]int64) (int, []int64) {
	ringStart, ringEnd := ringNodeIDs[0], ringNodeIDs[len(ringNodeIDs)-1]
	for i, nodeChain := range nodeChains {
		chainStart, chainEnd := nodeChain[0], nodeChain[len(nodeChain)-1]
		switch {
		case ringEnd == chainStart:
			return i, append(ringNodeIDs, nodeChain[1:]...)
		case ringEnd == chainEnd:
			return i, append(ringNodeIDs, reversed(nodeChain)[1:]...)
		case ringStart == chainEnd:
			return i, append(slices.Clone(nodeChain), ringNodeIDs[1:]...)
		case ringStart == chainStart:
			return i, append(reversed(nodeChain), ringNodeIDs[1:]...)
		}
	}
	return -1, nil
}

func reversed(nodeIDs []int64) []int64 {
	reversedNodeIDs := slices.Clone(nodeIDs)
	slices.Reverse(reversedNodeIDs)
	return reversedNodeIDs
}

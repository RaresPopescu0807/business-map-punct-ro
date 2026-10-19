package boundaries

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/qedus/osmpbf"
)

// Run extracts official county boundaries from the Romania OSM PBF file and saves them to outPath.
func Run(pbfPath, outPath string) error {
	t0 := time.Now()
	pbfPath = geo.ResolvePath(pbfPath)
	outPath = geo.ResolvePath(outPath)

	fmt.Println("======================================================================")
	fmt.Println("🗺️  PIPELINE STEP: EXTRACT OFFICIAL COUNTY BOUNDARIES FROM OSM PBF")
	fmt.Println("======================================================================")
	fmt.Printf("• Source PBF: %s\n", pbfPath)
	fmt.Printf("• Output:     %s\n\n", outPath)

	fmt.Println("📥 Pass 1: Scanning OSM Relations for Romanian County Boundaries (admin_level=4)...")
	f1, err := os.Open(pbfPath)
	if err != nil {
		return fmt.Errorf("open PBF pass 1: %w", err)
	}
	defer f1.Close()

	d1 := osmpbf.NewDecoder(f1)
	_ = d1.Start(runtime.GOMAXPROCS(0))

	type CountyRelInfo struct {
		Name   string
		ISO    string
		WayIDs []int64
	}

	countyRels := make(map[string]*CountyRelInfo)
	neededWays := make(map[int64]bool)

	for {
		v, err := d1.Decode()
		if err == io.EOF {
			break
		} else if err != nil {
			break
		}
		if r, ok := v.(*osmpbf.Relation); ok {
			if r.Tags["boundary"] == "administrative" && r.Tags["admin_level"] == "4" {
				iso := r.Tags["ISO3166-2"]
				if strings.HasPrefix(iso, "RO-") {
					name := r.Tags["name"]
					cr := &CountyRelInfo{
						Name: name,
						ISO:  iso,
					}
					for _, m := range r.Members {
						if m.Type == osmpbf.WayType && (m.Role == "outer" || m.Role == "") {
							cr.WayIDs = append(cr.WayIDs, m.ID)
							neededWays[m.ID] = true
						}
					}
					countyRels[iso] = cr
				}
			}
		}
	}
	fmt.Printf("✅ Found %d Romanian administrative county relations (%d boundary ways)\n\n", len(countyRels), len(neededWays))

	fmt.Println("📥 Pass 2: Extracting boundary way node definitions...")
	f2, err := os.Open(pbfPath)
	if err != nil {
		return fmt.Errorf("open PBF pass 2: %w", err)
	}
	defer f2.Close()

	d2 := osmpbf.NewDecoder(f2)
	_ = d2.Start(runtime.GOMAXPROCS(0))

	type WayInfo struct {
		ID      int64
		NodeIDs []int64
	}
	wayNodes := make(map[int64][]int64)
	neededNodes := make(map[int64]bool)

	for {
		v, err := d2.Decode()
		if err == io.EOF {
			break
		} else if err != nil {
			break
		}
		if w, ok := v.(*osmpbf.Way); ok {
			if neededWays[w.ID] {
				wayNodes[w.ID] = w.NodeIDs
				for _, nid := range w.NodeIDs {
					neededNodes[nid] = true
				}
			}
		}
	}
	fmt.Printf("✅ Extracted %d boundary ways (%d unique boundary nodes)\n\n", len(wayNodes), len(neededNodes))

	fmt.Println("📥 Pass 3: Resolving node GPS coordinates...")
	f3, err := os.Open(pbfPath)
	if err != nil {
		return fmt.Errorf("open PBF pass 3: %w", err)
	}
	defer f3.Close()

	d3 := osmpbf.NewDecoder(f3)
	_ = d3.Start(runtime.GOMAXPROCS(0))

	nodeCoords := make(map[int64]geo.Point, len(neededNodes))

	for {
		v, err := d3.Decode()
		if err == io.EOF {
			break
		} else if err != nil {
			break
		}
		if n, ok := v.(*osmpbf.Node); ok {
			if neededNodes[n.ID] {
				nodeCoords[n.ID] = geo.Point{Lat: n.Lat, Lon: n.Lon}
			}
		}
	}
	fmt.Printf("✅ Resolved coordinates for %d boundary nodes\n\n", len(nodeCoords))

	fmt.Println("📐 Assembling topological polygon rings for 42 counties...")
	var allCounties []geo.CountyPolygon

	for iso, cr := range countyRels {
		var unjoined [][]int64
		for _, wid := range cr.WayIDs {
			if nodes, ok := wayNodes[wid]; ok && len(nodes) > 1 {
				copied := make([]int64, len(nodes))
				copy(copied, nodes)
				unjoined = append(unjoined, copied)
			}
		}

		var rings [][]geo.Point

		for len(unjoined) > 0 {
			currChain := unjoined[0]
			unjoined = unjoined[1:]

			changed := true
			for changed {
				changed = false
				head := currChain[0]
				tail := currChain[len(currChain)-1]

				if head == tail && len(currChain) > 2 {
					break
				}

				for idx, other := range unjoined {
					oHead := other[0]
					oTail := other[len(other)-1]

					if tail == oHead {
						currChain = append(currChain, other[1:]...)
						unjoined = append(unjoined[:idx], unjoined[idx+1:]...)
						changed = true
						break
					} else if tail == oTail {
						for k := len(other) - 2; k >= 0; k-- {
							currChain = append(currChain, other[k])
						}
						unjoined = append(unjoined[:idx], unjoined[idx+1:]...)
						changed = true
						break
					} else if head == oTail {
						newChain := make([]int64, 0, len(other)+len(currChain)-1)
						newChain = append(newChain, other...)
						newChain = append(newChain, currChain[1:]...)
						currChain = newChain
						unjoined = append(unjoined[:idx], unjoined[idx+1:]...)
						changed = true
						break
					} else if head == oHead {
						newChain := make([]int64, 0, len(other)+len(currChain)-1)
						for k := len(other) - 1; k >= 0; k-- {
							newChain = append(newChain, other[k])
						}
						newChain = append(newChain, currChain[1:]...)
						currChain = newChain
						unjoined = append(unjoined[:idx], unjoined[idx+1:]...)
						changed = true
						break
					}
				}
			}

			if currChain[0] == currChain[len(currChain)-1] && len(currChain) >= 4 {
				var pts []geo.Point
				for _, nid := range currChain {
					if pt, ok := nodeCoords[nid]; ok {
						pts = append(pts, pt)
					}
				}
				if len(pts) >= 4 {
					rings = append(rings, pts)
				}
			} else {
				var pts []geo.Point
				for _, nid := range currChain {
					if pt, ok := nodeCoords[nid]; ok {
						pts = append(pts, pt)
					}
				}
				if len(pts) >= 3 {
					rings = append(rings, pts)
				}
			}
		}

		minLat, maxLat := 90.0, -90.0
		minLon, maxLon := 180.0, -180.0
		for _, ring := range rings {
			for _, pt := range ring {
				if pt.Lat < minLat {
					minLat = pt.Lat
				}
				if pt.Lat > maxLat {
					maxLat = pt.Lat
				}
				if pt.Lon < minLon {
					minLon = pt.Lon
				}
				if pt.Lon > maxLon {
					maxLon = pt.Lon
				}
			}
		}

		allCounties = append(allCounties, geo.CountyPolygon{
			Name:     cr.Name,
			ISO:      iso,
			MinLat:   minLat,
			MaxLat:   maxLat,
			MinLon:   minLon,
			MaxLon:   maxLon,
			Polygons: rings,
		})
	}

	sort.Slice(allCounties, func(i, j int) bool {
		return allCounties[i].ISO < allCounties[j].ISO
	})

	outData, err := json.Marshal(allCounties)
	if err != nil {
		return fmt.Errorf("marshal county data: %w", err)
	}
	if err := os.WriteFile(outPath, outData, 0644); err != nil {
		return fmt.Errorf("write %s: %w", outPath, err)
	}

	fmt.Printf("🎉 Successfully saved %d county boundaries to %s (%.2f MB) in %v!\n",
		len(allCounties), outPath, float64(len(outData))/(1024*1024), time.Since(t0).Round(time.Millisecond))
	return nil
}

// RunBoundaries is an alias for Run.
func RunBoundaries(pbfPath, outPath string) error {
	return Run(pbfPath, outPath)
}

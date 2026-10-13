package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/qedus/osmpbf"
)

func RunBoundaries(pbfPath, outPath string) error {
	t0 := time.Now()
	pbfPath = resolvePath(pbfPath)
	outPath = resolvePath(outPath)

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
	f1.Close()
	fmt.Printf("✅ Found %d county relations, requiring %d outer boundary ways\n", len(countyRels), len(neededWays))

	fmt.Println("📥 Pass 2: Scanning OSM Ways for boundary node sequences...")
	f2, err := os.Open(pbfPath)
	if err != nil {
		return fmt.Errorf("open PBF pass 2: %w", err)
	}
	defer f2.Close()

	d2 := osmpbf.NewDecoder(f2)
	_ = d2.Start(runtime.GOMAXPROCS(0))

	wayNodes := make(map[int64][]int64, len(neededWays))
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
	f2.Close()
	fmt.Printf("✅ Loaded %d boundary ways, requiring %d boundary nodes\n", len(wayNodes), len(neededNodes))

	fmt.Println("📥 Pass 3: Scanning OSM Nodes for boundary coordinates...")
	f3, err := os.Open(pbfPath)
	if err != nil {
		return fmt.Errorf("open PBF pass 3: %w", err)
	}
	defer f3.Close()

	d3 := osmpbf.NewDecoder(f3)
	_ = d3.Start(runtime.GOMAXPROCS(0))

	nodeCoords := make(map[int64]Point, len(neededNodes))

	for {
		v, err := d3.Decode()
		if err == io.EOF {
			break
		} else if err != nil {
			break
		}
		if n, ok := v.(*osmpbf.Node); ok {
			if neededNodes[n.ID] {
				nodeCoords[n.ID] = Point{Lat: n.Lat, Lon: n.Lon}
			}
		}
	}
	f3.Close()
	fmt.Printf("✅ Loaded %d boundary node coordinates\n", len(nodeCoords))

	fmt.Println("🔄 Pass 4: Stitching ways into closed boundary rings...")
	var allCounties []CountyPolygon

	for iso, cr := range countyRels {
		type Segment struct {
			start int64
			end   int64
			nodes []int64
		}
		var segments []Segment
		for _, wid := range cr.WayIDs {
			nids := wayNodes[wid]
			if len(nids) >= 2 {
				segments = append(segments, Segment{
					start: nids[0],
					end:   nids[len(nids)-1],
					nodes: nids,
				})
			}
		}

		var rings [][]Point
		used := make([]bool, len(segments))

		for i := 0; i < len(segments); i++ {
			if used[i] {
				continue
			}
			used[i] = true
			currChain := append([]int64{}, segments[i].nodes...)
			currEnd := segments[i].end
			currStart := segments[i].start

			for {
				extended := false
				for j := 0; j < len(segments); j++ {
					if used[j] {
						continue
					}
					if segments[j].start == currEnd {
						used[j] = true
						currChain = append(currChain, segments[j].nodes[1:]...)
						currEnd = segments[j].end
						extended = true
						break
					} else if segments[j].end == currEnd {
						used[j] = true
						rev := make([]int64, len(segments[j].nodes))
						for k := range segments[j].nodes {
							rev[k] = segments[j].nodes[len(segments[j].nodes)-1-k]
						}
						currChain = append(currChain, rev[1:]...)
						currEnd = rev[len(rev)-1]
						extended = true
						break
					}
				}
				if !extended || currEnd == currStart {
					break
				}
			}

			if len(currChain) >= 3 {
				var pts []Point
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

		allCounties = append(allCounties, CountyPolygon{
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

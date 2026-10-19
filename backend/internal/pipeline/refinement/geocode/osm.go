package geocode

import (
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

type poiLandmark struct {
	name string
	pt   geo.Point
}

type cityStreetRef struct {
	rawName string
	tokens  []string
	sp      *StreetPolyline
}

type StreetSegmentMeta struct {
	street   string
	city     string
	isInCity string
	county   string
	pt       geo.Point
}

type rawWayAddress struct {
	street    string
	houseNum  string
	city      string
	midNodeID int64
}

type rawWayStreet struct {
	street   string
	city     string
	isInCity string
	nodeIDs  []int64
}

type rawNamedArea struct {
	name     string
	city     string
	isInCity string
	nodeIDs  []int64
}

type rawNamedNode struct {
	name     string
	city     string
	isInCity string
	point    geo.Point
}

type rawBlockWay struct {
	block     string
	street    string
	city      string
	isInCity  string
	midNodeID int64
}

type rawNodeAddress struct {
	street   string
	houseNum string
	city     string
	point    geo.Point
}

// OSMSpatialIndex stores all spatial mappings extracted from OpenStreetMap data.
type OSMSpatialIndex struct {
	ExactAddresses             map[string]geo.Point
	StreetNumbers              map[string][]numberedPoint
	VillageNumbers             map[string]geo.Point
	VillageNumberSeries        map[string][]numberedPoint
	StreetPolylines            map[string]*StreetPolyline
	VillageRoads               map[string]*StreetPolyline
	NeighborhoodMap            map[string]geo.Point
	VillageResidentialCentroid map[string]geo.Point
	BlockBuildings             map[string]geo.Point
	POIMap                     map[string]poiLandmark
	VillageCenterMap           map[string]geo.Point
	CityStreets                map[string][]cityStreetRef
	ZipMap                     map[string]geo.Point
	CountyCentroids            map[string]geo.Point
	CL                         *geo.CountyLookup
	Grid                       *geo.LocalityGrid
}

func (idx *OSMSpatialIndex) IsInsideCountyBounds(point geo.Point, county string) bool {
	if point.Lat == 0 && point.Lon == 0 {
		return false
	}
	resolvedCounty := idx.CL.FindCounty(point)
	if resolvedCounty != "" {
		return resolvedCounty == geo.CleanText(county)
	}
	return false
}

// OSMIndexBuilder encapsulates state and operations for constructing an OSMSpatialIndex.
type OSMIndexBuilder struct {
	countyLookup               *geo.CountyLookup
	localityGrid               *geo.LocalityGrid
	exactAddresses             map[string]geo.Point
	streetNumbers              map[string][]numberedPoint
	villageNumbers             map[string]geo.Point
	villageNumberSeries        map[string][]numberedPoint
	streetPolylines            map[string]*StreetPolyline
	villageRoads               map[string]*StreetPolyline
	neighborhoodMap            map[string]geo.Point
	villageResidentialCentroid map[string]geo.Point
	blockBuildings             map[string]geo.Point
	poiMap                     map[string]poiLandmark
	villageCenterMap           map[string]geo.Point
	cityStreets                map[string][]cityStreetRef
	zipMap                     map[string]geo.Point
	countyCentroids            map[string]geo.Point
	streetByName               map[string][]StreetSegmentMeta
}

func newOSMIndexBuilder(localities []geo.Locality, grid *geo.LocalityGrid, countyLookup *geo.CountyLookup) *OSMIndexBuilder {
	countyCentroids := make(map[string]geo.Point)
	type countyStats struct {
		sumLat, sumLon float64
		count          int
	}
	statsByCounty := make(map[string]*countyStats)
	for _, locality := range localities {
		county := geo.CleanText(locality.County)
		if statsByCounty[county] == nil {
			statsByCounty[county] = &countyStats{}
		}
		statsByCounty[county].sumLat += locality.Lat
		statsByCounty[county].sumLon += locality.Lon
		statsByCounty[county].count++
	}
	for county, stats := range statsByCounty {
		if stats.count > 0 {
			countyCentroids[county] = geo.Point{
				Lat: stats.sumLat / float64(stats.count),
				Lon: stats.sumLon / float64(stats.count),
			}
		}
	}

	zipMap := make(map[string]geo.Point, 15000)
	for _, locality := range localities {
		if locality.Zip != "" {
			zipMap[locality.Zip] = geo.Point{Lat: locality.Lat, Lon: locality.Lon}
		}
	}

	villageCenterMap := make(map[string]geo.Point, 20000)
	for _, locality := range localities {
		county := geo.CleanText(locality.County)
		point := geo.Point{Lat: locality.Lat, Lon: locality.Lon}
		for _, candidateCity := range geo.GetCandidateCities(locality.Name) {
			villageKey := county + "|" + candidateCity
			if _, exists := villageCenterMap[villageKey]; !exists {
				villageCenterMap[villageKey] = point
			}
		}
	}

	return &OSMIndexBuilder{
		countyLookup:               countyLookup,
		localityGrid:               grid,
		exactAddresses:             make(map[string]geo.Point, 1500000),
		streetNumbers:              make(map[string][]numberedPoint, 300000),
		villageNumbers:             make(map[string]geo.Point, 500000),
		villageNumberSeries:        make(map[string][]numberedPoint, 50000),
		streetPolylines:            make(map[string]*StreetPolyline, 350000),
		villageRoads:               make(map[string]*StreetPolyline, 50000),
		neighborhoodMap:            make(map[string]geo.Point, 5000),
		villageResidentialCentroid: make(map[string]geo.Point, 30000),
		blockBuildings:             make(map[string]geo.Point, 50000),
		poiMap:                     make(map[string]poiLandmark, 30000),
		villageCenterMap:           villageCenterMap,
		cityStreets:                make(map[string][]cityStreetRef, 50000),
		zipMap:                     zipMap,
		countyCentroids:            countyCentroids,
		streetByName:               make(map[string][]StreetSegmentMeta, 150000),
	}
}

func (b *OSMIndexBuilder) addAddressPoint(county, city, street, houseNumber string, point geo.Point) {
	candidateCities := geo.GetCandidateCities(city)
	normalizedNumber, numericValue := parseNumber(houseNumber)

	if street != "" {
		streetVariants := normalizeStreetVariants(street)
		for _, candidateCity := range candidateCities {
			for _, streetVariant := range streetVariants {
				exactKey := county + "|" + candidateCity + "|" + streetVariant + "|" + normalizedNumber
				b.exactAddresses[exactKey] = point

				if numericValue > 0 {
					streetKey := county + "|" + candidateCity + "|" + streetVariant
					b.streetNumbers[streetKey] = append(b.streetNumbers[streetKey], numberedPoint{
						num: numericValue,
						pt:  point,
					})
				}
			}
		}
	}

	for _, candidateCity := range candidateCities {
		if _, isMajor := geo.MajorMunicipalities[candidateCity]; isMajor || candidateCity == "bucuresti" {
			continue
		}
		villageKey := county + "|" + candidateCity + "|" + normalizedNumber
		if _, exists := b.villageNumbers[villageKey]; !exists {
			b.villageNumbers[villageKey] = point
		}
		if numericValue > 0 {
			seriesKey := county + "|" + candidateCity
			b.villageNumberSeries[seriesKey] = append(b.villageNumberSeries[seriesKey], numberedPoint{
				num: numericValue,
				pt:  point,
			})
		}
	}
}

func (b *OSMIndexBuilder) resolveAddressPoint(street, houseNumber, explicitCity string, point geo.Point) {
	county := b.countyLookup.FindCounty(point)
	if county == "" {
		county = geo.CleanText(b.localityGrid.FindNearest(point.Lat, point.Lon).County)
	}

	city := explicitCity
	if county == "bucuresti" {
		city = "bucuresti"
	} else if city == "" && street != "" {
		city = b.inferCityFromNearestStreetSegment(street, county, point)
	}

	if city == "" {
		nearestLocality := b.localityGrid.FindNearestInCounty(point.Lat, point.Lon, county)
		city = nearestLocality.Name
	}

	b.addAddressPoint(county, city, street, houseNumber, point)
}

func (b *OSMIndexBuilder) inferCityFromNearestStreetSegment(street, county string, point geo.Point) string {
	cleanedStreet := geo.CleanText(street)
	segments, exists := b.streetByName[cleanedStreet]
	if !exists {
		return ""
	}

	var bestSegment *StreetSegmentMeta
	minDistance := 1000.0
	for i := range segments {
		if segments[i].county != county {
			continue
		}
		dist := geo.DistanceMeters(point, segments[i].pt)
		if dist < minDistance {
			minDistance = dist
			bestSegment = &segments[i]
		}
	}

	if bestSegment != nil {
		if bestSegment.city != "" {
			return bestSegment.city
		}
		if bestSegment.isInCity != "" {
			return bestSegment.isInCity
		}
	}
	return ""
}

func (b *OSMIndexBuilder) addPOI(rawName string, point geo.Point, explicitCity, explicitIsIn string) {
	cleanedName := geo.CleanText(rawName)
	if len(cleanedName) < 3 {
		return
	}

	county := b.countyLookup.FindCounty(point)
	if county == "" {
		county = geo.CleanText(b.localityGrid.FindNearest(point.Lat, point.Lon).County)
	}
	nearestLocality := b.localityGrid.FindNearestInCounty(point.Lat, point.Lon, county)

	candidateCities := make([]string, 0, 4)
	if explicitCity != "" {
		candidateCities = append(candidateCities, geo.GetCandidateCities(explicitCity)...)
	}
	if explicitIsIn != "" {
		candidateCities = append(candidateCities, geo.GetCandidateCities(explicitIsIn)...)
	}
	candidateCities = append(candidateCities, geo.GetCandidateCities(nearestLocality.Name)...)
	if county == "bucuresti" {
		candidateCities = append(candidateCities, "bucuresti")
	}

	poiObject := poiLandmark{name: rawName, pt: point}
	b.poiMap[county+"|"+cleanedName] = poiObject
	for _, candidateCity := range candidateCities {
		b.poiMap[county+"|"+candidateCity+"|"+cleanedName] = poiObject
	}
}

// BuildOSMSpatialIndex runs a 2-pass scan over the OSM PBF file and builds the spatial index.
func BuildOSMSpatialIndex(pbfPath string, localities []geo.Locality, grid *geo.LocalityGrid, countyLookup *geo.CountyLookup) (*OSMSpatialIndex, error) {
	pbfPath = geo.ResolvePath(pbfPath)
	fmt.Printf("📥 Scanning OpenStreetMap PBF: %s\n", pbfPath)
	scanStartTime := time.Now()

	builder := newOSMIndexBuilder(localities, grid, countyLookup)

	// 1. Pass 1: Scan Ways & collect required node IDs
	pbfFile1, err := os.Open(pbfPath)
	if err != nil {
		return nil, fmt.Errorf("open PBF pass 1: %w", err)
	}
	decoder1 := osmpbf.NewDecoder(pbfFile1)
	_ = decoder1.Start(runtime.GOMAXPROCS(0))

	neededNodes := make(map[int64]bool, 5000000)

	var addressWays []rawWayAddress
	var streetWays []rawWayStreet
	var suburbWays []rawNamedArea
	var poiWays []rawNamedArea
	var residentialWays []rawNamedArea
	var suburbNodes []rawNamedNode
	var poiNodes []rawNamedNode
	var blockWays []rawBlockWay

	for {
		entity, err := decoder1.Decode()
		if err == io.EOF {
			break
		}
		if err != nil {
			pbfFile1.Close()
			return nil, fmt.Errorf("pass 1 decoding error: %w", err)
		}

		if node, isNode := entity.(*osmpbf.Node); isNode {
			name := node.Tags["name"]
			place := node.Tags["place"]
			tourism := node.Tags["tourism"]
			amenity := node.Tags["amenity"]
			industrial := node.Tags["industrial"]

			if (place == "suburb" || place == "neighbourhood" || place == "quarter") && name != "" {
				suburbNodes = append(suburbNodes, rawNamedNode{
					name:     name,
					city:     node.Tags["addr:city"],
					isInCity: node.Tags["is_in:city"],
					point:    geo.Point{Lat: node.Lat, Lon: node.Lon},
				})
			}
			if name != "" && (tourism != "" || amenity != "" || industrial != "") {
				poiNodes = append(poiNodes, rawNamedNode{
					name:     name,
					city:     node.Tags["addr:city"],
					isInCity: node.Tags["is_in:city"],
					point:    geo.Point{Lat: node.Lat, Lon: node.Lon},
				})
			}
			continue
		}

		if way, isWay := entity.(*osmpbf.Way); isWay {
			if len(way.NodeIDs) == 0 {
				continue
			}

			street := way.Tags["addr:street"]
			houseNumber := way.Tags["addr:housenumber"]
			highway := way.Tags["highway"]
			name := way.Tags["name"]
			landuse := way.Tags["landuse"]
			place := way.Tags["place"]
			tourism := way.Tags["tourism"]
			amenity := way.Tags["amenity"]
			industrial := way.Tags["industrial"]
			block := way.Tags["addr:block"]
			if block == "" {
				block = way.Tags["building:block"]
			}

			city := way.Tags["addr:city"]
			isInCity := way.Tags["is_in:city"]
			if isInCity == "" {
				isInCity = way.Tags["is_in:town"]
			}
			if isInCity == "" {
				isInCity = way.Tags["is_in:municipality"]
			}

			midNode := way.NodeIDs[len(way.NodeIDs)/2]

			if houseNumber != "" {
				neededNodes[midNode] = true
				addressWays = append(addressWays, rawWayAddress{
					street:    street,
					houseNum:  houseNumber,
					city:      city,
					midNodeID: midNode,
				})
			}

			if highway != "" && name != "" {
				for _, nodeID := range way.NodeIDs {
					neededNodes[nodeID] = true
				}
				streetWays = append(streetWays, rawWayStreet{
					street:   name,
					city:     city,
					isInCity: isInCity,
					nodeIDs:  way.NodeIDs,
				})
			}

			if (place == "suburb" || place == "neighbourhood" || place == "quarter") && name != "" {
				for _, nodeID := range way.NodeIDs {
					neededNodes[nodeID] = true
				}
				suburbWays = append(suburbWays, rawNamedArea{
					name:     name,
					city:     city,
					isInCity: isInCity,
					nodeIDs:  way.NodeIDs,
				})
			}

			if name != "" && (tourism != "" || amenity != "" || industrial != "") {
				for _, nodeID := range way.NodeIDs {
					neededNodes[nodeID] = true
				}
				poiWays = append(poiWays, rawNamedArea{
					name:     name,
					city:     city,
					isInCity: isInCity,
					nodeIDs:  way.NodeIDs,
				})
			}

			if landuse == "residential" {
				for _, nodeID := range way.NodeIDs {
					neededNodes[nodeID] = true
				}
				residentialWays = append(residentialWays, rawNamedArea{
					city:     city,
					isInCity: isInCity,
					nodeIDs:  way.NodeIDs,
				})
			}

			if block != "" {
				neededNodes[midNode] = true
				blockWays = append(blockWays, rawBlockWay{
					block:     geo.CleanText(block),
					street:    street,
					city:      city,
					isInCity:  isInCity,
					midNodeID: midNode,
				})
			}
		}
	}
	pbfFile1.Close()

	// 2. Pass 2: Resolve Node Coordinates
	pbfFile2, err := os.Open(pbfPath)
	if err != nil {
		return nil, fmt.Errorf("open PBF pass 2: %w", err)
	}
	decoder2 := osmpbf.NewDecoder(pbfFile2)
	_ = decoder2.Start(runtime.GOMAXPROCS(0))

	nodeCoordinates := make(map[int64]geo.Point, len(neededNodes))
	var addressNodes []rawNodeAddress

	for {
		entity, err := decoder2.Decode()
		if err == io.EOF {
			break
		}
		if err != nil {
			pbfFile2.Close()
			return nil, fmt.Errorf("pass 2 decoding error: %w", err)
		}

		if node, isNode := entity.(*osmpbf.Node); isNode {
			point := geo.Point{Lat: node.Lat, Lon: node.Lon}
			if neededNodes[node.ID] {
				nodeCoordinates[node.ID] = point
			}

			houseNumber := node.Tags["addr:housenumber"]
			if houseNumber != "" {
				addressNodes = append(addressNodes, rawNodeAddress{
					street:   node.Tags["addr:street"],
					houseNum: houseNumber,
					city:     node.Tags["addr:city"],
					point:    point,
				})
			}
		}
	}
	pbfFile2.Close()

	// 3. Process Street Ways and Polylines
	builder.processStreetWays(streetWays, nodeCoordinates)

	// 4. Resolve Address Points (Nodes & Ways)
	for _, addressNode := range addressNodes {
		builder.resolveAddressPoint(addressNode.street, addressNode.houseNum, addressNode.city, addressNode.point)
	}
	for _, addressWay := range addressWays {
		if point, exists := nodeCoordinates[addressWay.midNodeID]; exists {
			builder.resolveAddressPoint(addressWay.street, addressWay.houseNum, addressWay.city, point)
		}
	}

	// 5. Finalize Street Polylines and Orientation
	builder.finalizeStreetPolylines()

	// 6. Process Suburbs / Neighborhoods
	builder.processSuburbs(suburbNodes, suburbWays, nodeCoordinates)

	// 7. Process Residential Areas
	builder.processResidentialAreas(residentialWays, nodeCoordinates)

	// 8. Process Block Buildings
	builder.processBlockBuildings(blockWays, nodeCoordinates)

	// 9. Process POIs / Landmarks
	for _, poiNode := range poiNodes {
		builder.addPOI(poiNode.name, poiNode.point, poiNode.city, poiNode.isInCity)
	}
	for _, poiWay := range poiWays {
		point, hasValidPoint := calculateWayCentroid(poiWay.nodeIDs, nodeCoordinates)
		if hasValidPoint {
			builder.addPOI(poiWay.name, point, poiWay.city, poiWay.isInCity)
		}
	}

	fmt.Printf("✅ OSM Multi-Tier Index Ready in %v\n", time.Since(scanStartTime).Round(time.Millisecond))
	fmt.Printf("   • Exact street addresses:        %d\n", len(builder.exactAddresses))
	fmt.Printf("   • Streets with number series:    %d\n", len(builder.streetNumbers))
	fmt.Printf("   • Rural village house numbers:   %d\n", len(builder.villageNumbers))
	fmt.Printf("   • Street polylines loaded:       %d\n", len(builder.streetPolylines))
	fmt.Printf("   • Neighborhoods/Suburbs indexed: %d\n", len(builder.neighborhoodMap))
	fmt.Printf("   • Village residential centroids: %d\n", len(builder.villageResidentialCentroid))
	fmt.Printf("   • Block buildings indexed:       %d\n", len(builder.blockBuildings))
	fmt.Printf("   • POI / Landmarks indexed:       %d\n", len(builder.poiMap))

	return &OSMSpatialIndex{
		ExactAddresses:             builder.exactAddresses,
		StreetNumbers:              builder.streetNumbers,
		VillageNumbers:             builder.villageNumbers,
		VillageNumberSeries:        builder.villageNumberSeries,
		StreetPolylines:            builder.streetPolylines,
		VillageRoads:               builder.villageRoads,
		NeighborhoodMap:            builder.neighborhoodMap,
		VillageResidentialCentroid: builder.villageResidentialCentroid,
		BlockBuildings:             builder.blockBuildings,
		POIMap:                     builder.poiMap,
		VillageCenterMap:           builder.villageCenterMap,
		CityStreets:                builder.cityStreets,
		ZipMap:                     builder.zipMap,
		CountyCentroids:            builder.countyCentroids,
		CL:                         countyLookup,
		Grid:                       grid,
	}, nil
}

func (b *OSMIndexBuilder) processStreetWays(streetWays []rawWayStreet, nodeCoords map[int64]geo.Point) {
	for _, streetWay := range streetWays {
		points := make([]geo.Point, 0, len(streetWay.nodeIDs))
		for _, nodeID := range streetWay.nodeIDs {
			if point, exists := nodeCoords[nodeID]; exists {
				points = append(points, point)
			}
		}
		if len(points) < 2 {
			continue
		}

		firstPoint := points[0]
		nearestCounty := b.countyLookup.FindCounty(firstPoint)
		if nearestCounty == "" {
			nearestCounty = geo.CleanText(b.localityGrid.FindNearest(firstPoint.Lat, firstPoint.Lon).County)
		}
		nearestLocality := b.localityGrid.FindNearestInCounty(firstPoint.Lat, firstPoint.Lon, nearestCounty)

		candidateCities := b.buildCandidateCitiesForWay(streetWay.city, streetWay.isInCity, nearestLocality.Name, nearestCounty, firstPoint)
		streetVariants := normalizeStreetVariants(streetWay.street)

		for _, candidateCity := range candidateCities {
			for _, streetVariant := range streetVariants {
				streetKey := nearestCounty + "|" + candidateCity + "|" + streetVariant
				polyline, exists := b.streetPolylines[streetKey]
				if !exists {
					b.streetPolylines[streetKey] = &StreetPolyline{Points: points}
				} else {
					polyline.Points = append(polyline.Points, points...)
				}
			}

			if _, isMajor := geo.MajorMunicipalities[candidateCity]; !isMajor && candidateCity != "bucuresti" {
				villageKey := nearestCounty + "|" + candidateCity
				villageRoad, exists := b.villageRoads[villageKey]
				if !exists {
					b.villageRoads[villageKey] = &StreetPolyline{Points: points}
				} else {
					villageRoad.Points = append(villageRoad.Points, points...)
				}
			}
		}

		cleanedStreet := geo.CleanText(streetWay.street)
		b.streetByName[cleanedStreet] = append(b.streetByName[cleanedStreet], StreetSegmentMeta{
			street:   cleanedStreet,
			city:     streetWay.city,
			isInCity: streetWay.isInCity,
			county:   nearestCounty,
			pt:       firstPoint,
		})
	}
}

func (b *OSMIndexBuilder) buildCandidateCitiesForWay(city, isInCity, nearestLocName, county string, firstPoint geo.Point) []string {
	candidateList := make([]string, 0, 8)
	if city != "" {
		candidateList = append(candidateList, geo.GetCandidateCities(city)...)
	}
	if isInCity != "" {
		candidateList = append(candidateList, geo.GetCandidateCities(isInCity)...)
	}
	candidateList = append(candidateList, geo.GetCandidateCities(nearestLocName)...)

	for _, neighbor := range b.localityGrid.FindNearby(firstPoint.Lat, firstPoint.Lon, 7500.0) {
		if geo.CleanText(neighbor.County) == county {
			candidateList = append(candidateList, geo.GetCandidateCities(neighbor.Name)...)
		}
	}

	for municipalityName, municipalityPoint := range geo.MajorMunicipalities {
		if geo.DistanceMeters(firstPoint, municipalityPoint) <= 10000.0 {
			candidateList = append(candidateList, municipalityName)
		}
	}
	if county == "bucuresti" {
		candidateList = append(candidateList, "bucuresti")
	}

	cityMap := make(map[string]bool, len(candidateList))
	uniqueCities := make([]string, 0, len(candidateList))
	for _, candidate := range candidateList {
		if !cityMap[candidate] && candidate != "" {
			cityMap[candidate] = true
			uniqueCities = append(uniqueCities, candidate)
		}
	}
	return uniqueCities
}

func (b *OSMIndexBuilder) finalizeStreetPolylines() {
	for streetKey, list := range b.streetNumbers {
		sort.Slice(list, func(i, j int) bool { return list[i].num < list[j].num })
		b.streetNumbers[streetKey] = list
	}
	for villageKey, list := range b.villageNumberSeries {
		sort.Slice(list, func(i, j int) bool { return list[i].num < list[j].num })
		b.villageNumberSeries[villageKey] = list
	}

	for streetKey, polyline := range b.streetPolylines {
		if len(polyline.Points) < 2 {
			continue
		}
		cumDists := make([]float64, len(polyline.Points))
		var totalDistance float64
		for i := 1; i < len(polyline.Points); i++ {
			totalDistance += geo.DistanceMeters(polyline.Points[i-1], polyline.Points[i])
			cumDists[i] = totalDistance
		}
		polyline.CumDists = cumDists
		polyline.Length = totalDistance

		if numberList, exists := b.streetNumbers[streetKey]; exists && len(numberList) > 0 {
			polyline.MinNum = numberList[0].num
			polyline.MaxNum = numberList[len(numberList)-1].num

			if len(numberList) >= 2 && len(polyline.Points) >= 2 {
				dStartToLow := geo.DistanceMeters(polyline.Points[0], numberList[0].pt)
				dEndToLow := geo.DistanceMeters(polyline.Points[len(polyline.Points)-1], numberList[0].pt)
				if dEndToLow < dStartToLow {
					for i, j := 0, len(polyline.Points)-1; i < j; i, j = i+1, j-1 {
						polyline.Points[i], polyline.Points[j] = polyline.Points[j], polyline.Points[i]
					}
					var reversedDistance float64
					cumDists[0] = 0
					for i := 1; i < len(polyline.Points); i++ {
						reversedDistance += geo.DistanceMeters(polyline.Points[i-1], polyline.Points[i])
						cumDists[i] = reversedDistance
					}
					polyline.CumDists = cumDists
				}
			}
		}

		parts := strings.Split(streetKey, "|")
		if len(parts) == 3 {
			county, cityName, streetName := parts[0], parts[1], parts[2]
			distinctiveTokens := getDistinctiveTokens(streetName)
			if len(distinctiveTokens) > 0 {
				cityKey := county + "|" + cityName
				b.cityStreets[cityKey] = append(b.cityStreets[cityKey], cityStreetRef{
					rawName: streetName,
					tokens:  distinctiveTokens,
					sp:      polyline,
				})
			}
		}
	}

	for villageKey, villageRoad := range b.villageRoads {
		if len(villageRoad.Points) < 2 {
			continue
		}
		cumDists := make([]float64, len(villageRoad.Points))
		var totalDist float64
		for i := 1; i < len(villageRoad.Points); i++ {
			totalDist += geo.DistanceMeters(villageRoad.Points[i-1], villageRoad.Points[i])
			cumDists[i] = totalDist
		}
		villageRoad.CumDists = cumDists
		villageRoad.Length = totalDist
		b.villageRoads[villageKey] = villageRoad
	}
}

func (b *OSMIndexBuilder) processSuburbs(suburbNodes []rawNamedNode, suburbWays []rawNamedArea, nodeCoords map[int64]geo.Point) {
	for _, suburbNode := range suburbNodes {
		cleanedName := geo.CleanText(suburbNode.name)
		candidateCities := b.resolveCandidateCitiesForPoint(suburbNode.city, suburbNode.isInCity, suburbNode.point, 10000.0)
		county := b.resolveCountyForPoint(suburbNode.point)

		for _, city := range candidateCities {
			key := county + "|" + city + "|" + cleanedName
			b.neighborhoodMap[key] = suburbNode.point
		}
	}

	for _, suburbWay := range suburbWays {
		centroid, hasCentroid := calculateWayCentroid(suburbWay.nodeIDs, nodeCoords)
		if !hasCentroid {
			continue
		}
		cleanedName := geo.CleanText(suburbWay.name)
		candidateCities := b.resolveCandidateCitiesForPoint(suburbWay.city, suburbWay.isInCity, centroid, 12000.0)
		county := b.resolveCountyForPoint(centroid)

		for _, city := range candidateCities {
			key := county + "|" + city + "|" + cleanedName
			if _, exists := b.neighborhoodMap[key]; !exists {
				b.neighborhoodMap[key] = centroid
			}
		}
	}
}

func (b *OSMIndexBuilder) processResidentialAreas(residentialWays []rawNamedArea, nodeCoords map[int64]geo.Point) {
	for _, residentialWay := range residentialWays {
		centroid, hasCentroid := calculateWayCentroid(residentialWay.nodeIDs, nodeCoords)
		if !hasCentroid {
			continue
		}
		county := b.resolveCountyForPoint(centroid)
		nearestLocality := b.localityGrid.FindNearestInCounty(centroid.Lat, centroid.Lon, county)

		for _, candidateCity := range geo.GetCandidateCities(nearestLocality.Name) {
			if _, isMajor := geo.MajorMunicipalities[candidateCity]; isMajor || candidateCity == "bucuresti" {
				continue
			}
			villageKey := county + "|" + candidateCity
			if _, exists := b.villageResidentialCentroid[villageKey]; !exists {
				b.villageResidentialCentroid[villageKey] = centroid
			}
		}
	}
}

func (b *OSMIndexBuilder) processBlockBuildings(blockWays []rawBlockWay, nodeCoords map[int64]geo.Point) {
	for _, blockWay := range blockWays {
		point, exists := nodeCoords[blockWay.midNodeID]
		if !exists {
			continue
		}

		candidateCities := b.resolveCandidateCitiesForPoint(blockWay.city, blockWay.isInCity, point, 7000.0)
		county := b.resolveCountyForPoint(point)
		cleanedStreet := geo.CleanText(blockWay.street)

		for _, city := range candidateCities {
			if cleanedStreet != "" {
				for _, streetVariant := range normalizeStreetVariants(cleanedStreet) {
					b.blockBuildings[county+"|"+city+"|"+streetVariant+"|"+blockWay.block] = point
				}
			}
			for neighborhoodKey, neighborhoodPoint := range b.neighborhoodMap {
				parts := strings.Split(neighborhoodKey, "|")
				if len(parts) == 3 && parts[0] == county && parts[1] == city {
					if geo.DistanceMeters(point, neighborhoodPoint) <= 800.0 {
						b.blockBuildings[county+"|"+city+"|"+parts[2]+"|"+blockWay.block] = point
					}
				}
			}
			if _, isMajor := geo.MajorMunicipalities[city]; !isMajor && city != "bucuresti" {
				localityBlockKey := county + "|" + city + "|" + blockWay.block
				if _, exists := b.blockBuildings[localityBlockKey]; !exists {
					b.blockBuildings[localityBlockKey] = point
				}
			}
		}
	}
}

func (b *OSMIndexBuilder) resolveCountyForPoint(point geo.Point) string {
	county := b.countyLookup.FindCounty(point)
	if county == "" {
		return geo.CleanText(b.localityGrid.FindNearest(point.Lat, point.Lon).County)
	}
	return county
}

func (b *OSMIndexBuilder) resolveCandidateCitiesForPoint(city, isInCity string, point geo.Point, municipalityMaxDistance float64) []string {
	county := b.resolveCountyForPoint(point)
	nearestLocality := b.localityGrid.FindNearestInCounty(point.Lat, point.Lon, county)

	candidateList := make([]string, 0, 8)
	if city != "" {
		candidateList = append(candidateList, geo.GetCandidateCities(city)...)
	}
	if isInCity != "" {
		candidateList = append(candidateList, geo.GetCandidateCities(isInCity)...)
	}
	candidateList = append(candidateList, geo.GetCandidateCities(nearestLocality.Name)...)

	for municipalityName, municipalityPoint := range geo.MajorMunicipalities {
		if geo.DistanceMeters(point, municipalityPoint) <= municipalityMaxDistance {
			candidateList = append(candidateList, municipalityName)
		}
	}
	if county == "bucuresti" {
		candidateList = append(candidateList, "bucuresti")
	}
	return candidateList
}

func calculateWayCentroid(nodeIDs []int64, nodeCoords map[int64]geo.Point) (geo.Point, bool) {
	var sumLat, sumLon, count float64
	for _, nodeID := range nodeIDs {
		if point, exists := nodeCoords[nodeID]; exists {
			sumLat += point.Lat
			sumLon += point.Lon
			count++
		}
	}
	if count == 0 {
		return geo.Point{}, false
	}
	return geo.Point{Lat: sumLat / count, Lon: sumLon / count}, true
}

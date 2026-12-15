package geocode

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode/placement_rules"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/overture"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/places"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/sources/osm"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

func box(minLat, minLon, maxLat, maxLon float64) [][]geo.Point {
	return [][]geo.Point{{
		{Lat: minLat, Lon: minLon}, {Lat: maxLat, Lon: minLon}, {Lat: maxLat, Lon: maxLon},
		{Lat: minLat, Lon: maxLon}, {Lat: minLat, Lon: minLon},
	}}
}

func pt(lat, lon float64) *geo.Point { return &geo.Point{Lat: lat, Lon: lon} }

func eastWestStreet(osmName string, lat, fromLon, toLon float64) osm.StreetWay {
	return osm.StreetWay{Name: osmName, Points: []geo.Point{{Lat: lat, Lon: fromLon}, {Lat: lat, Lon: toLon}}}
}

// renamedStreet is a street that OSM also knows by osmOtherNames.
func renamedStreet(osmName string, lat, fromLon, toLon float64, osmOtherNames ...string) osm.StreetWay {
	osmStreet := eastWestStreet(osmName, lat, fromLon, toLon)
	osmStreet.OtherNames = osmOtherNames
	return osmStreet
}

func osmHouse(taggedStreet, houseNumber string, lat, lon float64) osm.Address {
	return osm.Address{StreetName: taggedStreet, HouseNumber: houseNumber, Point: geo.Point{Lat: lat, Lon: lon}}
}

// testMap is a tiny Cluj (a city and a commune of two villages) and Bucharest (two sectors).
func testMap() *places.Index {
	return places.Build(&osm.Extract{
		Boundaries: []osm.Boundary{
			{CountyName: "Cluj", Name: "Cluj-Napoca", UATKind: address.Municipiu, Rings: box(46.70, 23.50, 46.80, 23.70)},
			{CountyName: "Cluj", Name: "Florești", UATKind: address.Comuna, Rings: box(46.70, 23.40, 46.80, 23.50)},
			// OSM names this commune after one of the two villages of its name, Gilău-Sălicea.
			{CountyName: "Cluj", Name: "Gilău", UATKind: address.Comuna, Rings: box(46.60, 23.40, 46.70, 23.50)},
			{CountyName: "Cluj", Name: "Feleacu", UATKind: address.Comuna, Rings: box(46.60, 23.50, 46.70, 23.70)},
			// OSM names this commune after its seat village; the register calls it "Porumbeni".
			{CountyName: "Harghita", Name: "Porumbenii Mari", UATKind: address.Comuna, Rings: box(46.20, 25.10, 46.30, 25.20)},
			{CountyName: "București", Name: "București", UATKind: address.Municipiu, Rings: box(44.44, 26.00, 44.50, 26.20)},
			{CountyName: "Bihor", Name: "Nucet", UATKind: address.Oras, Rings: box(46.40, 22.50, 46.50, 22.60)}, // a small town
		},
		Outlines: []osm.Outline{
			{Name: "Sectorul 1", Rings: box(44.44, 26.00, 44.50, 26.10)},
			{Name: "Sectorul 2", Rings: box(44.44, 26.10, 44.50, 26.20)},
			// Luna de Sus mapped as an area that reaches towards Tăuți.
			{Name: "Luna de Sus", Rings: box(46.715, 23.405, 46.732, 23.446)},
		},
		Places: []osm.Place{
			{Name: "Cluj-Napoca", PlaceTag: "city", Point: geo.Point{Lat: 46.77, Lon: 23.59}},
			{Name: "București", PlaceTag: "city", Point: geo.Point{Lat: 44.46, Lon: 26.15}}, // inside sector 2's outline
			{Name: "Nucet", PlaceTag: "town", Point: geo.Point{Lat: 46.45, Lon: 22.55}},
			{Name: "Florești", PlaceTag: "village", Point: geo.Point{Lat: 46.745, Lon: 23.49}},
			{Name: "Gilău", PlaceTag: "village", Point: geo.Point{Lat: 46.65, Lon: 23.45}},
			{Name: "Sălicea", PlaceTag: "village", Point: geo.Point{Lat: 46.66, Lon: 23.42}},
			{Name: "Feleacu", PlaceTag: "village", Point: geo.Point{Lat: 46.65, Lon: 23.60}},
			{Name: "Luna de Sus", PlaceTag: "village", Point: geo.Point{Lat: 46.72, Lon: 23.42}},
			{Name: "Tăuți - Florești", PlaceTag: "village", Point: geo.Point{Lat: 46.73, Lon: 23.45}}, // named with its commune
			{Name: "Someșeni", PlaceTag: "village", Point: geo.Point{Lat: 46.79, Lon: 23.69}},         // villages
			{Name: "Sânnicoară", PlaceTag: "village", Point: geo.Point{Lat: 46.71, Lon: 23.69}},       // of the city
			{Name: "Porumbenii Mari", PlaceTag: "village", Point: geo.Point{Lat: 46.25, Lon: 25.15}},
			{Name: "Porumbenii Mici", PlaceTag: "village", Point: geo.Point{Lat: 46.22, Lon: 25.12}},
		},
		Streets: []osm.StreetWay{
			eastWestStreet("Strada Avram Iancu", 46.770, 23.580, 23.600),
			// A long street without house numbers in OSM, starting near the city's centre and
			// mapped as two ways, the second drawn backwards.
			eastWestStreet("Strada Mihai Bravu", 46.750, 23.600, 23.620),
			eastWestStreet("Strada Mihai Bravu", 46.750, 23.640, 23.620),
			// A road OSM names only by its number, from the city's centre eastwards.
			eastWestStreet("DN1", 46.762, 23.590, 23.650),
			// A long street whose few OSM houses are numbered towards the centre.
			eastWestStreet("Strada Tăbăcarilor", 46.755, 23.600, 23.640),
			// A street of Feleacu just past Cluj-Napoca's border, as OSM draws it.
			eastWestStreet("Strada Dinu Lipatti", 46.698, 23.600, 23.610),
			eastWestStreet("Șoseaua de Centură", 44.495, 26.180, 26.190), // sector 2
			eastWestStreet("Strada Alexandru Ioan Cuza", 46.760, 23.580, 23.600),
			eastWestStreet("Strada Ion Ghica", 46.750, 23.580, 23.600),
			eastWestStreet("Strada Doamna Ghica", 46.755, 23.580, 23.600),
			eastWestStreet("Strada Teilor", 46.740, 23.580, 23.600),
			eastWestStreet("Aleea Teilor", 46.730, 23.580, 23.600),
			eastWestStreet("Strada Principală", 46.745, 23.470, 23.490), // village Florești
			eastWestStreet("Strada Principală", 46.720, 23.410, 23.430), // village Luna de Sus
			eastWestStreet("Strada Mehedinți", 46.765, 23.580, 23.600),
			eastWestStreet("Bulevardul Eroilor", 46.775, 23.600, 23.620),
			eastWestStreet("Intrarea Eroilor", 46.776, 23.610, 23.611),
			eastWestStreet("Strada 13 Mai", 46.735, 23.580, 23.600),
			eastWestStreet("Strada a I-a", 46.725, 23.580, 23.600),
			eastWestStreet("Strada 2", 46.723, 23.580, 23.600), // numbered streets, written two ways
			// A boulevard and a lane off it, mapped under the same name as a Strada.
			eastWestStreet("Bulevardul 1 Decembrie 1918", 46.785, 23.580, 23.600),
			{Name: "Strada 1 Decembrie 1918", Points: []geo.Point{{Lat: 46.7852, Lon: 23.585}, {Lat: 46.7860, Lon: 23.585}}},
			eastWestStreet("Strada Constantin Arion", 46.715, 23.580, 23.600),
			eastWestStreet("Bulevardul Unirii", 46.785, 23.600, 23.620),
			eastWestStreet("Splaiul Unirii", 46.795, 23.600, 23.620),
			eastWestStreet("Calea Aurel Vlaicu", 46.705, 23.600, 23.620),
			eastWestStreet("Strada Madrid", 46.795, 23.680, 23.690),       // in Someșeni, has nr. 60
			eastWestStreet("Bulevardul Madrid", 46.765, 23.600, 23.610),   // in the city
			eastWestStreet("Strada Aurel Vlaicu", 46.708, 23.640, 23.641), // a stub
			eastWestStreet("Strada Oașului", 46.789, 23.670, 23.680),      // in Someșeni
			eastWestStreet("Strada Lungă", 46.728, 23.440, 23.444),        // inside Luna de Sus, nearer to the Tăuți node
			eastWestStreet("Strada Lungă", 46.733, 23.455, 23.458),        // in Tăuți
			eastWestStreet("Strada Viilor", 46.742, 23.474, 23.477),       // Florești village, 2.4 km from Tăuți
			eastWestStreet("Strada Cireșului", 46.742, 23.485, 23.488),    // Florești village, 3.1 km from Tăuți
			eastWestStreet("Calea Victoriei", 44.450, 26.090, 26.095),
			eastWestStreet("Calea Victoriei", 44.450, 26.095, 26.105), // continues into sector 2
			eastWestStreet("Strada Morii", 46.790, 23.680, 23.690),    // in Someșeni
			eastWestStreet("Strada Morii", 46.7005, 23.520, 23.530),   // in the city, far away
			eastWestStreet("Strada Gării", 46.780, 23.600, 23.630),    // in the city ...
			eastWestStreet("Strada Gării", 46.780, 23.630, 23.680),    // ... continuing into Someșeni
			eastWestStreet("Strada Anul 1821", 46.712, 23.550, 23.560),
			eastWestStreet("Strada Arhitect Ion Mincu", 46.718, 23.550, 23.560),
			eastWestStreet("Strada Ioan Slavici", 46.7030, 23.520, 23.530),
			eastWestStreet("Strada General Mociulschi", 46.7060, 23.520, 23.530),
			eastWestStreet("Strada Topliceanu Vasile", 46.7090, 23.520, 23.530),
			eastWestStreet("Strada Creangă", 46.7115, 23.520, 23.530),
			eastWestStreet("Strada Sfântul Gheorghe", 46.7135, 23.520, 23.530),
			eastWestStreet("Aleea Luiza Mioara Mirea", 46.7215, 23.520, 23.530),
			renamedStreet("Strada Poienii", 46.7235, 23.520, 23.530, "Rét utca"), // its Hungarian name
			eastWestStreet("Strada Gheorghe Costaforu", 46.7255, 23.520, 23.530),
			eastWestStreet("Strada Ioan Nechita", 46.7275, 23.520, 23.530),
			eastWestStreet("Aleea Răchitei", 46.7295, 23.520, 23.530),
			eastWestStreet("Strada George Bernard Shaw", 46.7315, 23.520, 23.530),
			eastWestStreet("Strada Petre Carp", 46.7335, 23.520, 23.530),
			eastWestStreet("Strada I. Gh. Duca", 46.7355, 23.520, 23.530),
			eastWestStreet("Strada Aviator Niegel", 46.7375, 23.520, 23.530),
			eastWestStreet("Strada Dimitri Ivanovici Mendeleev", 46.7395, 23.520, 23.530),
			eastWestStreet("Strada Pelbartus", 46.7415, 23.520, 23.530),
			eastWestStreet("Strada Cătălina Varga", 46.7495, 23.520, 23.530),
			eastWestStreet("Strada Marin Teodorescu Zavaidoc", 46.7435, 23.520, 23.530),
			eastWestStreet("Strada Martir Cornel Popescu (1918)", 46.7455, 23.520, 23.530),
			eastWestStreet("Strada Livezii", 46.7175, 23.520, 23.530),  // a Strada and a Drumul of one name,
			eastWestStreet("Drumul Livezii", 46.7195, 23.520, 23.530),  // neither dwarfing the other
			eastWestStreet("Strada Fabricii", 46.7155, 23.520, 23.530), // two stretches of one street,
			eastWestStreet("Strada Fabricii", 46.7155, 23.537, 23.547), // 530 m apart
			eastWestStreet("Strada Pictor George Demetrescu Mirea", 46.716, 23.550, 23.560),
			eastWestStreet("Strada Mihai Eminescu", 46.714, 23.550, 23.560),
			eastWestStreet("Bulevardul Brăilei", 46.719, 23.600, 23.610), // one street mapped in two
			eastWestStreet("Strada Brăilei", 46.719, 23.610, 23.620),     // pieces of different types
			eastWestStreet("Strada Horia", 46.711, 23.550, 23.560),
			eastWestStreet("Bulevardul Dimitrie Pompeiu", 44.475, 26.120, 26.130), // in sector 2
			eastWestStreet("Strada Ion Brezoianu", 44.455, 26.040, 26.050),        // in sector 1 ...
			eastWestStreet("Strada Brezoi", 44.458, 26.060, 26.070),               // ... as is this
			eastWestStreet("Strada Xenopol D. Alexandru", 44.452, 26.110, 26.120), // in sector 2
			eastWestStreet("Calea Eroilor", 44.468, 26.030, 26.040),               // in sector 1
			eastWestStreet("Strada Pompieri", 44.466, 26.050, 26.060),             // in sector 1
			eastWestStreet("Strada Rahovei", 44.472, 26.040, 26.050),              // in sector 1
			eastWestStreet("Strada Revoluției din 1989", 44.474, 26.040, 26.050),  // in sector 1
			eastWestStreet("Strada Jean Alexandru Steriadi", 44.476, 26.040, 26.050),
			eastWestStreet("Strada Buzoieni", 44.478, 26.040, 26.050),         // in sector 1
			eastWestStreet("Strada Niegel", 44.4795, 26.040, 26.050),          // in sector 1
			eastWestStreet("Drumul Nisipoasa", 44.482, 26.050, 26.060),        // in sector 1, with a short
			eastWestStreet("Strada Nisipoasă", 44.499, 26.090, 26.091),        // namesake at its edge
			eastWestStreet("Strada Cartier 1 Mai", 44.486, 26.050, 26.060),    // a street named after its quarter
			eastWestStreet("Parcul Industrial Nucet", 46.460, 22.540, 22.545), // the road of an industrial park
			eastWestStreet("Calea Călărași", 44.445, 26.150, 26.170),          // an artery of sector 2 ...
			eastWestStreet("Strada Călărași", 44.448, 26.180, 26.181),         // ... and a short namesake
			eastWestStreet("Strada Ferme A", 44.462, 26.010, 26.015),          // streets named by a letter,
			eastWestStreet("Strada Ferme M", 44.464, 26.010, 26.015),          // in sector 1
			eastWestStreet("Strada Hotarului", 44.460, 26.1005, 26.1015),      // in sector 2, along sector 1
			eastWestStreet("Strada Carol", 44.480, 26.030, 26.040),            // in sector 1
			eastWestStreet("Bulevardul Carol", 44.480, 26.160, 26.170),        // in sector 2
			// In sector 2, formerly named like Bulevardul Carol, which keeps "CAROL".
			renamedStreet("Bulevardul Regele Ferdinand", 44.490, 26.140, 26.150, "Strada Grănicerilor", "Strada Carol"),
		},
		Addresses: []osm.Address{
			osmHouse("Strada Niegel", "7", 44.4797, 26.044),
			osmHouse("Drumul Nisipoasa", "71", 44.4822, 26.055),
			osmHouse("Strada Avram Iancu", "1", 46.7702, 23.581),
			osmHouse("Strada Tăbăcarilor", "80", 46.7552, 23.602),
			osmHouse("Strada Tăbăcarilor", "70", 46.7552, 23.606),
			osmHouse("Strada Dinu Lipatti", "10", 46.6982, 23.605),
			osmHouse("Strada 1 Decembrie 1918", "F2", 46.7858, 23.5852), // a block given as the house number
			osmHouse("Strada Avram Iancu", "3", 46.7702, 23.582),
			osmHouse("Strada Avram Iancu", "5", 46.7702, 23.583),
			osmHouse("Strada Avram Iancu", "9", 46.7702, 23.585),
			osmHouse("Strada Avram Iancu", "2", 46.7698, 23.581),
			osmHouse("Strada Avram Iancu", "4", 46.7698, 23.582),
			osmHouse("Strada Alexandru Ioan Cuza", "10", 46.7602, 23.590),
			osmHouse("Strada Principală", "100", 46.7452, 23.480),
			osmHouse("Strada Principală", "102", 46.7452, 23.482), // the seat village's is the longer
			osmHouse("Strada Principală", "100", 46.7202, 23.420),
			{PlaceName: "Luna de Sus", HouseNumber: "12", Point: geo.Point{Lat: 46.721, Lon: 23.421}},
			osmHouse("Strada Polonă", "1", 44.47, 26.15), // a street only in sector 2
			osmHouse("Mehedinti", "3", 46.7652, 23.585),  // tagged without the street type
			osmHouse("Strada Constantin Arion", "5", 46.7152, 23.59),
			osmHouse("Bulevardul Unirii", "10", 46.7852, 23.61),
			osmHouse("Strada Madrid", "60", 46.7952, 23.685),
			osmHouse("Calea Aurel Vlaicu", "1", 46.7052, 23.601),
			osmHouse("Calea Aurel Vlaicu", "3", 46.7052, 23.603),
			osmHouse("Calea Aurel Vlaicu", "5", 46.7052, 23.605),
			osmHouse("Calea Aurel Vlaicu", "7", 46.7052, 23.607),
			// Houses of Strada Oașului tagged with the city rather than Someșeni, with and
			// without the street type.
			{StreetName: "Strada Oașului", CityName: "Cluj-Napoca", HouseNumber: "7", Point: geo.Point{Lat: 46.7892, Lon: 23.672}},
			{StreetName: "Oașului", CityName: "Cluj-Napoca", HouseNumber: "9", Point: geo.Point{Lat: 46.7892, Lon: 23.674}},
			osmHouse("Splaiul Unirii", "20", 46.7952, 23.61),
			osmHouse("Bulevardul Brăilei", "157", 46.7192, 23.605),
			osmHouse("Calea Călărași", "10", 44.4452, 26.152),
			osmHouse("Calea Călărași", "20", 44.4452, 26.156),
			{StreetName: "Strada Brăilei", HouseNumber: "200", Postcode: "400700", Point: geo.Point{Lat: 46.7192, Lon: 23.615}},
			// Addresses tagged with postal codes, along each of the two Unirii.
			{StreetName: "Bulevardul Unirii", HouseNumber: "30", Postcode: "400500", Point: geo.Point{Lat: 46.7852, Lon: 23.615}},
			{StreetName: "Splaiul Unirii", HouseNumber: "40", Postcode: "400600", Point: geo.Point{Lat: 46.7952, Lon: 23.618}},
			osmHouse("Strada Arhitect Ion Mincu", "3", 46.7182, 23.552),
			osmHouse("Strada Aviator Niegel", "5", 46.7377, 23.525),
			// A neighbourhood OSM knows only from its addresses, blocks given as house numbers.
			osmHouse("Strada Cartier Zorilor 2", "Bl. A1", 46.752, 23.590),
			osmHouse("Strada Cartier Zorilor 2", "Bl. A2", 46.753, 23.591), // another A2 is by Avram Iancu
			osmHouse("Strada Cartier Zorilor 2", "Bl. A3", 46.754, 23.592),
			osmHouse("Strada Cartier Zorilor 1", "", 46.762, 23.605), // its one address, without a number
		},
		Areas: []osm.Area{
			{Name: "Zona Industrială Est", Point: geo.Point{Lat: 46.78, Lon: 23.65}},
			{Name: "Unirii", Point: geo.Point{Lat: 46.79, Lon: 23.63}},     // a district named like the two streets
			{Name: "Mănăștur", Point: geo.Point{Lat: 46.755, Lon: 23.560}}, // a suburb, mapped as a place=suburb node
			{Name: "Mănăștur", Point: geo.Point{Lat: 46.757, Lon: 23.562}}, // ... and as its area
		},
		Blocks: []osm.Block{
			{BlockKey: "a2", Point: geo.Point{Lat: 46.7703, Lon: 23.5875}},
			{BlockKey: "j4", Point: geo.Point{Lat: 46.7953, Lon: 23.615}},  // next to Splaiul Unirii
			{BlockKey: "k1", Point: geo.Point{Lat: 46.7083, Lon: 23.6405}}, // next to Strada Aurel Vlaicu
			{BlockKey: "c5", Point: geo.Point{Lat: 46.7565, Lon: 23.561}},  // in Mănăștur
			// Two blocks B9 near Strada Avram Iancu, one of a side street.
			{BlockKey: "b9", StreetName: "Strada Avram Iancu", Point: geo.Point{Lat: 46.7705, Lon: 23.590}},
			{BlockKey: "b9", StreetName: "Strada Mehedinți", Point: geo.Point{Lat: 46.7690, Lon: 23.586}},
			// Block B8 by Strada Avram Iancu, tagged with no street, and one of a side street.
			{BlockKey: "b8", Point: geo.Point{Lat: 46.7705, Lon: 23.595}},
			{BlockKey: "b8", StreetName: "Strada Mehedinți", Point: geo.Point{Lat: 46.7690, Lon: 23.586}},
		},
	})
}

// testResolver resolves against the test map.
func testResolver() *resolver {
	return newResolver(testMap())
}

func TestResolverLadder(t *testing.T) {
	resolver := testResolver()
	tests := []struct {
		name                             string
		county, locality, street, number string
		block                            string
		sector                           int
		rule                             string
		lat, lon                         float64 // expected point, 0 = not checked
	}{
		{"exact house", "Cluj", "Municipiul Cluj-Napoca", "Str. AVRAM IANCU", "5", "", 0, "house", 46.7702, 23.583},
		{"interpolated on the odd side", "Cluj", "Municipiul Cluj-Napoca", "Str. AVRAM IANCU", "7", "", 0, "interpolated", 46.7702, 23.584},
		{"next odd house", "Cluj", "Municipiul Cluj-Napoca", "Str. AVRAM IANCU", "11", "", 0, "nearest_house", 46.7702, 23.585},
		{"same number other suffix", "Cluj", "Municipiul Cluj-Napoca", "Str. AVRAM IANCU", "4A", "", 0, "nearest_house", 46.7698, 23.582},
		{"house unknown: the highest number known on the street, at its end", "Cluj", "Municipiul Cluj-Napoca", "Str. AVRAM IANCU", "99", "", 0, "number_along_street", 46.770, 23.600},
		{"no number: the street's anchor", "Cluj", "Municipiul Cluj-Napoca", "Str. AVRAM IANCU", "", "", 0, "street", 46.770, 23.590},
		{"a street with notes after it", "Cluj", "Municipiul Cluj-Napoca", "Str. AVRAM IANCU, PAVILION ADM", "5", "", 0, "house", 46.7702, 23.583},
		{"a corner: the first street that is in OSM", "Cluj", "Municipiul Cluj-Napoca", "Str. NEGĂSITĂ si AVRAM IANCU", "5", "", 0, "house", 46.7702, 23.583},
		{"a road and kilometre after the street", "Cluj", "Municipiul Cluj-Napoca", "Str. AVRAM IANCU DN 1 KM 5", "", "", 0, "street", 46.770, 23.590},
		{"a road by its number, a kilometre from the centre", "Cluj", "Municipiul Cluj-Napoca", "DN 1, KM 2", "", "", 0, "number_along_street", 46.762, 23.6162},
		{"a kilometre past the road's end in the city", "Cluj", "Municipiul Cluj-Napoca", "Drumul Național 1", "KM 489", "", 0, "street", 46.762, 23.620},
		{"block on the street", "Cluj", "Municipiul Cluj-Napoca", "Str. AVRAM IANCU", "", "A2", 0, "street.block", 46.7703, 23.5875},
		{"of two blocks of that name, the street's own", "Cluj", "Municipiul Cluj-Napoca", "Str. AVRAM IANCU", "", "B9", 0, "street.block", 46.7705, 23.590},
		{"an untagged block before another street's", "Cluj", "Municipiul Cluj-Napoca", "Str. AVRAM IANCU", "", "B8", 0, "street.block", 46.7705, 23.595},
		{"initials", "Cluj", "Municipiul Cluj-Napoca", "Str. AL. I. CUZA", "10", "", 0, "house", 46.7602, 23.590},
		{"surname shared by two streets", "Cluj", "Municipiul Cluj-Napoca", "Str. GHICA", "1", "", 0, "number_along_street", 0, 0},
		{"untyped means strada", "Cluj", "Municipiul Cluj-Napoca", "TEILOR", "", "", 0, "street", 46.740, 23.590},
		{"aleea is not strada", "Cluj", "Municipiul Cluj-Napoca", "Aleea TEILOR", "", "", 0, "street", 46.730, 23.590},
		{"street of the right village", "Cluj", "Sat Luna de Sus, Comuna Floreşti", "Str. PRINCIPALĂ", "100", "", 0, "house", 46.7202, 23.420},
		{"village not said: the longer of two village streets that have the house", "Cluj", "Comuna Floreşti", "Str. PRINCIPALĂ", "100", "", 0, "house", 46.7452, 23.480},
		{"village not said, street not found: the commune's seat", "Cluj", "Comuna Floreşti", "Str. NEGĂSITĂ", "5", "", 0, "locality.centre", 46.745, 23.49},
		{"never another UAT's street", "Cluj", "Municipiul Cluj-Napoca", "Str. PRINCIPALĂ", "100", "", 0, "locality.centre", 0, 0},
		{"village numbering", "Cluj", "Sat Luna de Sus, Comuna Floreşti", "", "12", "", 0, "house", 46.721, 23.421},
		{"named area", "Cluj", "Municipiul Cluj-Napoca", "Zona Industriala Est", "", "", 0, "area", 46.78, 23.65},
		{"house tagged without street type", "Cluj", "Municipiul Cluj-Napoca", "MEHEDINŢI", "3", "", 0, "house", 46.7652, 23.585},
		{"main street over the intrare", "Cluj", "Municipiul Cluj-Napoca", "EROILOR", "", "", 0, "street", 46.775, 23.610},
		{"1 Mai is not 13 Mai", "Cluj", "Municipiul Cluj-Napoca", "Str. 1 MAI", "", "", 0, "locality.centre", 0, 0},
		{"commune named after its seat in OSM", "Harghita", "Sat Porumbenii Mici, Comuna Porumbeni", "", "", "", 0, "village.centre", 46.22, 25.12},
		{"a street that dwarfs its namesake", "Cluj", "Municipiul Cluj-Napoca", "AUREL VLAICU", "", "", 0, "street", 46.705, 23.610},
		{"house tags of one street join it", "Cluj", "Municipiul Cluj-Napoca", "OAŞULUI", "9", "", 0, "house", 46.7892, 23.674},
		{"a first name left by a title is no surname", "Cluj", "Municipiul Cluj-Napoca", "LAZĂR GHEORGHE", "", "", 0, "locality.centre", 0, 0},
		{"a town address may lie in its villages", "Cluj", "Municipiul Cluj-Napoca", "MADRID", "60", "", 0, "house", 46.7952, 23.685},
		{"without a number the town's own street wins", "Cluj", "Municipiul Cluj-Napoca", "MADRID", "", "", 0, "street", 46.765, 23.605},
		{"extra initial", "Cluj", "Municipiul Cluj-Napoca", "C. C. ARION", "5", "", 0, "house", 46.7152, 23.59},
		{"roman numerals are not initials", "Cluj", "Municipiul Cluj-Napoca", "Str. a IV-a", "", "", 0, "locality.centre", 0, 0},
		{"the house number tells two main streets apart", "Cluj", "Municipiul Cluj-Napoca", "UNIRII", "20", "", 0, "house", 46.7952, 23.61},
		{"two main streets, no number: not their namesake district either", "Cluj", "Municipiul Cluj-Napoca", "UNIRII", "", "", 0, "street", 0, 0},
		{"settlement named with its commune", "Cluj", "Sat Tăuţi, Comuna Floreşti", "", "", "", 0, "village.centre", 46.73, 23.45},
		{"street of the neighbouring village, close by", "Cluj", "Sat Tăuţi, Comuna Floreşti", "Str. VIILOR", "", "", 0, "street", 46.742, 23.4755},
		{"street of the neighbouring village, too far", "Cluj", "Sat Tăuţi, Comuna Floreşti", "Str. CIREŞULUI", "", "", 0, "village.centre", 46.73, 23.45},
		{"the outline decides the village", "Cluj", "Sat Tăuţi, Comuna Floreşti", "Str. LUNGĂ", "", "", 0, "street", 46.733, 23.4565},
		{"bucharest street, stretch in the sector", "Bucureşti", "Bucureşti Sectorul 1", "Calea VICTORIEI", "", "", 1, "street", 44.450, 26.0925},
		{"two streets of the same name in a city", "Cluj", "Sat Someşeni, Municipiul Cluj-Napoca", "Str. MORII", "", "", 0, "street", 46.790, 23.685},
		{"same name in two places of a town", "Cluj", "Sat Sânnicoară, Municipiul Cluj-Napoca", "Str. MORII", "", "", 0, "village.centre", 46.71, 23.69},
		{"a town's street that does not reach the village", "Cluj", "Sat Sânnicoară, Municipiul Cluj-Napoca", "Str. GĂRII", "", "", 0, "village.centre", 46.71, 23.69},
		{"a numbered street, the ordinal written in digits", "Cluj", "Municipiul Cluj-Napoca", "Str. A 1-A", "", "", 0, "street", 46.725, 23.59},
		{"a numbered street, the article run in", "Cluj", "Municipiul Cluj-Napoca", "AI-A", "", "", 0, "street", 46.725, 23.59},
		{"a numbered street, the ordinal for its number", "Cluj", "Municipiul Cluj-Napoca", "a II-a", "", "", 0, "street", 46.723, 23.59},
		{"a numbered street, the ordinal written out", "Cluj", "Municipiul Cluj-Napoca", "Str. a Doua", "", "", 0, "street", 46.723, 23.59},
		{"a block given as OSM's house number", "Cluj", "Municipiul Cluj-Napoca", "1 DECEMBRIE 1918", "60", "F2", 0, "street.block", 46.7858, 23.5852},
		{"a street mapped in adjoining pieces of two types", "Cluj", "Municipiul Cluj-Napoca", "1 DECEMBRIE 1918", "", "", 0, "street", 46.785, 23.59},
		{"a street past the town's border is the neighbour's", "Cluj", "Municipiul Cluj-Napoca", "DINU LIPATTI", "10", "", 0, "locality.centre", 0, 0},
		{"two forms apart", "Bucureşti", "Bucureşti Sectorul 2", "CENTURII", "", "", 2, "street", 44.495, 26.185},
		{"the village written after the street", "Cluj", "Municipiul Cluj-Napoca", "MORII SOMEŞENI", "", "", 0, "street", 46.790, 23.685},
		{"the village written after a street it lacks", "Cluj", "Municipiul Cluj-Napoca", "Str. GĂRII SÂNNICOARA", "", "", 0, "village.centre", 46.71, 23.69},
		{"a sector is not placed at its centre", "Bucureşti", "Bucureşti Sectorul 2", "Str. INEXISTENTA", "3", "", 2, "locality.centre", 0, 0},
		{"never a street of another sector", "Bucureşti", "Bucureşti Sectorul 1", "Str. POLONĂ", "1", "", 1, "locality.centre", 0, 0},
		{"a street along the sector's border", "Bucureşti", "Bucureşti Sectorul 1", "Str. HOTARULUI", "", "", 1, "street", 44.460, 26.101},
		{"the sector before the register's street type", "Bucureşti", "Bucureşti Sectorul 2", "Str. CAROL", "", "", 2, "street", 44.480, 26.165},
		{"surname written first", "Cluj", "Municipiul Cluj-Napoca", "Str. MINCU ION", "3", "", 0, "house", 46.7182, 23.552},
		{"surname written first, three words", "Cluj", "Municipiul Cluj-Napoca", "MIREA GEORGE DEMETRESCU", "", "", 0, "street", 46.716, 23.555},
		{"OSM writes the surname first, with an initial", "Bucureşti", "Bucureşti Sectorul 2", "Str. ALEXANDRU XENOPOL", "", "", 2, "street", 44.452, 26.115},
		{"both write initials", "Bucureşti", "Bucureşti Sectorul 2", "Str. A. D. XENOPOL", "", "", 2, "street", 44.452, 26.115},
		{"a letter naming a street is no initial", "Bucureşti", "Bucureşti Sectorul 1", "Str. M FERME", "", "", 1, "street", 44.464, 26.0125},
		{"another first name is another person", "Cluj", "Municipiul Cluj-Napoca", "Str. MINCU VASILE", "3", "", 0, "locality.centre", 0, 0},
		{"a letter dropped at the end", "Bucureşti", "Bucureşti Sectorul 2", "B-dul DIMITRIE POMPEI", "", "", 2, "street", 44.475, 26.125},
		{"a letter added at the end", "Cluj", "Municipiul Cluj-Napoca", "MIHAIL EMINESCU", "", "", 0, "street", 46.714, 23.555},
		{"a first name left out beats a letter at the end", "Bucureşti", "Bucureşti Sectorul 1", "Str. BREZOIANU", "", "", 1, "street", 44.455, 26.045},
		{"a letter that differs inside is another name", "Cluj", "Municipiul Cluj-Napoca", "Str. AVRUM IANCU", "", "", 0, "locality.centre", 0, 0},
		{"a variant of the first name", "Cluj", "Municipiul Cluj-Napoca", "ION SLAVICI", "", "", 0, "street", 46.7030, 23.525},
		{"a first name OSM leaves out after a rank", "Cluj", "Municipiul Cluj-Napoca", "G-RAL LEONARD MOCIULSCHI", "", "", 0, "street", 46.7060, 23.525},
		{"an abbreviated rank, the surname written first", "Cluj", "Municipiul Cluj-Napoca", "SG.MAJ. VASILE TOPLICEANU", "", "", 0, "street", 46.7090, 23.525},
		{"a first name OSM leaves out", "Cluj", "Municipiul Cluj-Napoca", "ION CREANGĂ", "", "", 0, "street", 46.7115, 23.525},
		{"two stretches of one street are one street", "Cluj", "Municipiul Cluj-Napoca", "FABRICII", "", "", 0, "street", 0, 0},
		{"a saint's name is no surname", "Cluj", "Municipiul Cluj-Napoca", "ION GHEORGHE", "", "", 0, "locality.centre", 0, 0},
		{"namesakes tried by size: the artery fits the number", "Bucureşti", "Bucureşti Sectorul 2", "CĂLĂRAŞI", "14", "", 2, "interpolated", 44.4452, 26.1536},
		{"namesakes the address fits none of", "Bucureşti", "Bucureşti Sectorul 2", "CĂLĂRAŞI", "", "", 2, "street", 0, 0},
		{"the register leaves out the genitive", "Bucureşti", "Bucureşti Sectorul 1", "EROI", "", "", 1, "street", 44.468, 26.035},
		{"OSM leaves out the genitive", "Bucureşti", "Bucureşti Sectorul 1", "Str. POMPIERILOR", "", "", 1, "street", 44.466, 26.055},
		{"the register leaves out the feminine genitive", "Bucureşti", "Bucureşti Sectorul 1", "RAHOVA", "", "", 1, "street", 44.472, 26.045},
		{"the register leaves out a connective", "Bucureşti", "Bucureşti Sectorul 1", "REVOLUŢIEI 1989", "", "", 1, "street", 44.474, 26.045},
		{"the street's name before a renaming", "Bucureşti", "Bucureşti Sectorul 2", "GRĂNICERILOR", "", "", 2, "street", 44.490, 26.145},
		{"a middle name left out", "Bucureşti", "Bucureşti Sectorul 1", "Str. JEAN STERIADI", "", "", 1, "street", 44.476, 26.045},
		{"a first name alone is no street", "Cluj", "Municipiul Cluj-Napoca", "MIHAI", "", "", 0, "locality.centre", 0, 0},
		{"a letter left out inside, the house found", "Bucureşti", "Bucureşti Sectorul 1", "NEGEL", "7", "", 1, "house", 44.4797, 26.044},
		{"a letter left out inside, nothing found on the street", "Bucureşti", "Bucureşti Sectorul 1", "NEGEL", "", "", 1, "locality.centre", 0, 0},
		{"the old spelling leaves out the glide i", "Bucureşti", "Bucureşti Sectorul 1", "BUZOENI", "", "", 1, "street", 44.478, 26.045},
		{"a letter changed inside one word, house not found: another word", "Bucureşti", "Bucureşti Sectorul 1", "BUZAIENI", "7", "", 1, "locality.centre", 0, 0},
		{"the block in the neighbourhood the register names", "Cluj", "Municipiul Cluj-Napoca", "ZORILOR 2", "", "A2", 0, "area.block", 46.753, 23.591},
		{"the block in a neighbourhood named as such", "Cluj", "Municipiul Cluj-Napoca", "Cart. ZORILOR 2", "", "A1", 0, "area.block", 46.752, 23.590},
		{"a block not in the neighbourhood: its centre", "Cluj", "Municipiul Cluj-Napoca", "ZORILOR 2", "", "Z9", 0, "area", 46.753, 23.591},
		{"a neighbourhood known from one address without a number", "Cluj", "Municipiul Cluj-Napoca", "ZORILOR 1", "", "B3", 0, "area", 46.762, 23.605},
		{"the block in a neighbourhood OSM maps", "Cluj", "Municipiul Cluj-Napoca", "Cart. MĂNĂŞTUR", "", "C5", 0, "area.block", 46.7565, 23.561},
		{"the surname first and the first names in another order", "Cluj", "Municipiul Cluj-Napoca", "MIREA MIOARA LUIZA", "", "", 0, "street", 46.7215, 23.525},
		{"the Hungarian name", "Cluj", "Municipiul Cluj-Napoca", "RÉT", "", "", 0, "street", 46.7235, 23.525},
		{"a surname written in two words", "Cluj", "Municipiul Cluj-Napoca", "PROF. GHEORGHE COSTA-FORU", "", "", 0, "street", 46.7255, 23.525},
		{"a first name left out before a short surname", "Cluj", "Municipiul Cluj-Napoca", "BERNARD SHAW", "", "", 0, "street", 46.7315, 23.525},
		{"an extra middle initial", "Cluj", "Municipiul Cluj-Napoca", "PETRE P. CARP", "", "", 0, "street", 46.7335, 23.525},
		{"G. for Gh.", "Cluj", "Municipiul Cluj-Napoca", "I.G.DUCA", "", "", 0, "street", 46.7355, 23.525},
		{"a letter added inside a six-letter word, the house found", "Cluj", "Municipiul Cluj-Napoca", "AVIATOR NEGEL", "5", "", 0, "house", 46.7377, 23.525},
		{"a Hungarian first name, surname first", "Cluj", "Municipiul Cluj-Napoca", "VARGA KATALIN", "", "", 0, "street", 46.7495, 23.525},
		{"a note in parentheses left out", "Cluj", "Municipiul Cluj-Napoca", "PELBARTUS (DE TIMISOARA)", "", "", 0, "street", 46.7415, 23.525},
		{"a note in parentheses that is part of the name", "Cluj", "Municipiul Cluj-Napoca", "MARIN TEODORESCU (ZAVAIDOC)", "", "", 0, "street", 46.7435, 23.525},
		{"OSM's note in parentheses", "Cluj", "Municipiul Cluj-Napoca", "MARTIR CORNEL POPESCU", "", "", 0, "street", 46.7455, 23.525},
		{"initials in another order", "Cluj", "Municipiul Cluj-Napoca", "IVANOVICI D. MENDELEEV", "", "", 0, "street", 46.7395, 23.525},
		{"an industrial park's road is no street named after the town", "Bihor", "Oraş Nucet", "NUCET", "", "", 0, "locality.centre", 46.45, 22.55},
		{"a street named after its quarter", "Bucureşti", "Bucureşti Sectorul 1", "1 MAI", "", "", 1, "street", 44.486, 26.055},
		{"a village of the town written as the street", "Cluj", "Municipiul Cluj-Napoca", "SOMEŞENI", "", "", 0, "village.centre", 46.79, 23.69},
		{"e for i in a long word", "Cluj", "Municipiul Cluj-Napoca", "IOAN NICHITA", "", "", 0, "street", 46.7275, 23.525},
		{"another word with e for i", "Cluj", "Municipiul Cluj-Napoca", "Aleea RACHETEI", "", "", 0, "locality.centre", 0, 0},
		{"letters doubled across words", "Bucureşti", "Bucureşti Sectorul 1", "E FERME", "", "", 1, "street", 0, 0},
		{"without a type, a Strada and a Drumul apart are ambiguous", "Cluj", "Municipiul Cluj-Napoca", "LIVEZII", "", "", 0, "street", 0, 0},
		{"the Drumul when the register says so", "Cluj", "Municipiul Cluj-Napoca", "DRUMUL LIVEZII", "", "", 0, "street", 46.7195, 23.525},
		{"Drumul is a street type: the house decides between namesakes", "Bucureşti", "Bucureşti Sectorul 1", "NISIPOASA", "71", "", 1, "house", 44.4822, 26.055},
		{"a small town's centre", "Bihor", "Oraş Nucet", "Str. INEXISTENTA", "1", "", 0, "locality.centre", 46.45, 22.55},
		{"a large city's centre is no position", "Cluj", "Municipiul Cluj-Napoca", "Str. INEXISTENTA", "1", "", 0, "locality.centre", 0, 0},
		{"the suburb the register names as its locality", "Cluj", "Loc. Mănăştur, Municipiul Cluj-Napoca", "Str. INEXISTENTA", "1", "", 0, "area.locality", 46.756, 23.561},
		{"a street found in that suburb still wins", "Cluj", "Loc. Mănăştur, Municipiul Cluj-Napoca", "Str. AVRAM IANCU", "5", "", 0, "house", 46.7702, 23.583},
		{"a locality that is neither a settlement nor a suburb", "Cluj", "Loc. Nicăieri, Municipiul Cluj-Napoca", "Str. INEXISTENTA", "1", "", 0, "locality.centre", 0, 0},
		{"a year that is the name", "Cluj", "Municipiul Cluj-Napoca", "Str. ANUL 1864", "", "", 0, "locality.centre", 0, 0},
		{"a commune OSM names after one of the villages of its name", "Cluj", "Sat Sălicea, Comuna Gilău-Sălicea", "", "", "", 0, "village.centre", 46.66, 23.42},
		{"unknown village: the one street of that name in the county", "Cluj", "Sat Nicăieri", "Str. AVRAM IANCU", "5", "", 0, "house", 0, 0},
		{"register could not place it: the one street of that name in the county", "Cluj", "***localitatea negasita***", "Str. AVRAM IANCU", "5", "", 0, "house", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolver.resolve(address.Parse(tt.county, tt.locality, tt.street, tt.number, tt.block, tt.sector))
			if got.RuleName != tt.rule {
				t.Fatalf("rule = %q (%s), want %q", got.RuleName, got.Detail, tt.rule)
			}
			// A company placed at the centre of a place is scattered over it (see TestScatter).
			maxMeters := 5.0
			if got.Precision >= placement_rules.AreaLevel {
				maxMeters = 3000
			}
			if tt.lat != 0 && geo.DistanceMeters(got.Point, geo.Point{Lat: tt.lat, Lon: tt.lon}) > maxMeters {
				t.Errorf("point = %v, want {%v %v}", got.Point, tt.lat, tt.lon)
			}
		})
	}
}

// TestTieBreakers tells Bulevardul and Splaiul Unirii apart by the rest of the address.
func TestTieBreakers(t *testing.T) {
	resolver := testResolver()
	tests := []struct {
		name, street, number, block, postcode string
		rule                                  string
		lat, lon                              float64
	}{
		{"block next to one of them", "UNIRII", "", "J4", "", "street.block", 46.7953, 23.615},
		{"postal code of one of them", "UNIRII", "", "", "400500", "street", 46.785, 23.610},
		{"house number and postal code agree", "UNIRII", "30", "", "400500", "house", 46.7852, 23.615},
		{"block and postal code disagree: the block's street, where the block is", "UNIRII", "", "J4", "400500", "street.block", 46.7953, 23.615},
		{"an old postal code says nothing: the guess", "UNIRII", "", "", "3400", "street", 0, 0},
		{"pieces of one street agree", "BRĂILEI", "157", "", "400700", "house", 46.7192, 23.605},
		{"house number and block disagree: the house number's street", "AUREL VLAICU", "3", "K1", "", "house", 46.7052, 23.603},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registerAddress := address.Parse("Cluj", "Municipiul Cluj-Napoca", tt.street, tt.number, tt.block, 0)
			registerAddress.Postcode = address.ParsePostcode(tt.postcode)
			got := resolver.resolve(registerAddress)
			if got.RuleName != tt.rule {
				t.Fatalf("rule = %q (%s), want %q", got.RuleName, got.Detail, tt.rule)
			}
			// A company placed at the centre of a place is scattered over it (see TestScatter).
			maxMeters := 5.0
			if got.Precision >= placement_rules.AreaLevel {
				maxMeters = 3000
			}
			if tt.lat != 0 && geo.DistanceMeters(got.Point, geo.Point{Lat: tt.lat, Lon: tt.lon}) > maxMeters {
				t.Errorf("point = %v, want {%v %v}", got.Point, tt.lat, tt.lon)
			}
		})
	}
}

func TestResolveSetsPlacements(t *testing.T) {
	companies := []repository.Company{
		{CUI: 1, County: "Cluj", Locality: "Municipiul Cluj-Napoca", Street: "Str. AVRAM IANCU", StreetNumber: "3"},
		{CUI: 2, County: "Cluj", Lat: 46770200, Lon: 23583000, GeocodePrecision: int16(placement_rules.Rooftop)}, // no locality: unplaced
	}
	resolveCompanies(testResolver(), companies, nil)
	if company := companies[0]; company.GeocodePrecision != int16(placement_rules.Rooftop) || company.Lat != 46770200 || company.Lon != 23582000 {
		t.Errorf("placed company = %+v", company)
	}
	if company := companies[1]; company.GeocodePrecision != 0 || company.Lat != 0 || company.Lon != 0 {
		t.Errorf("an unplaced company keeps no coordinates: %+v", company)
	}
}

// TestNumberAlongStreet places the numbers OSM does not have along the street, as far
// from its end nearer the centre as they are towards the highest number on it.
func TestNumberAlongStreet(t *testing.T) {
	resolver := testResolver()
	var addresses []address.Address
	for _, number := range []string{"10", "50", "100", ""} {
		addresses = append(addresses, address.Parse("Cluj", "Municipiul Cluj-Napoca", "Str. MIHAI BRAVU", number, "", 0))
	}
	want := []struct {
		rule string
		lon  float64
	}{{"number_along_street", 23.604}, {"number_along_street", 23.620}, {"number_along_street", 23.640}, {"street", 0}}
	for i, placement := range resolver.resolveAddresses(addresses, nil) {
		if placement.RuleName != want[i].rule || want[i].lon != 0 && (math.Abs(placement.Point.Lon-want[i].lon) > 0.0001 || math.Abs(placement.Point.Lat-46.750) > 0.0001) {
			t.Errorf("nr. %q: %s at %v (%s), want %s at lon %v", addresses[i].Number.Key, placement.RuleName, placement.Point, placement.Detail, want[i].rule, want[i].lon)
		}
	}

	// The street's houses, not its centre end, say where its numbers start: nr. 10 of 80 is
	// an eighth of the way from its far end.
	placement := resolver.resolve(address.Parse("Cluj", "Municipiul Cluj-Napoca", "Str. TĂBĂCARILOR", "10", "", 0))
	if placement.RuleName != "number_along_street" || math.Abs(placement.Point.Lon-23.635) > 0.0001 {
		t.Errorf("Tăbăcarilor nr. 10: %s at %v (%s), want number_along_street at lon 23.635", placement.RuleName, placement.Point, placement.Detail)
	}
}

// TestResolveAllConcurrently runs the resolver from many goroutines; run with -race.
func TestResolveAddressesConcurrently(t *testing.T) {
	resolver := testResolver()
	addresses := make([]address.Address, 2000)
	for i := range addresses {
		addresses[i] = address.Parse("Cluj", "Municipiul Cluj-Napoca", "Str. AVRAM IANCU", "7", "", 0)
	}
	for i, placement := range resolver.resolveAddresses(addresses, nil) {
		if placement.RuleName != "interpolated" {
			t.Fatalf("target %d: rule %q", i, placement.RuleName)
		}
	}
}

// TestScatter spreads the companies placed at a village's centre over its named streets, or
// around its centre when it has none, the same company always at the same point.
func TestScatter(t *testing.T) {
	resolver := testResolver()
	villageWithStreets := address.Parse("Cluj", "Sat Luna de Sus, Comuna Floreşti", "", "", "", 0)
	villageWithout := address.Parse("Harghita", "Sat Porumbenii Mici, Comuna Porumbeni", "", "", "", 0)
	addresses := []address.Address{villageWithStreets, villageWithStreets, villageWithStreets, villageWithout, villageWithout}
	placements := resolver.resolveAddresses(addresses, []uint64{1, 2, 1, 1, 2})
	for i, placement := range placements {
		if placement.RuleName != "village.centre" {
			t.Fatalf("address %d: rule %q, want village.centre", i, placement.RuleName)
		}
	}
	if placements[0].Point == placements[1].Point || placements[3].Point == placements[4].Point {
		t.Errorf("two companies at one point: %v %v, %v %v", placements[0].Point, placements[1].Point, placements[3].Point, placements[4].Point)
	}
	if placements[0].Point != placements[2].Point {
		t.Errorf("one seed, two points: %v, %v", placements[0].Point, placements[2].Point)
	}
	for _, placement := range placements[:3] {
		if lat := placement.Point.Lat; math.Abs(lat-46.720) > 1e-9 && math.Abs(lat-46.728) > 1e-9 { // Strada Principală, Strada Lungă
			t.Errorf("not on one of the village's streets: %v", placement.Point)
		}
	}
	for _, placement := range placements[3:] {
		if meters := geo.DistanceMeters(placement.Point, geo.Point{Lat: 46.22, Lon: 25.12}); meters > 300 {
			t.Errorf("%.0f m from the centre of a village without named streets", meters)
		}
	}
}

// TestOverturePlaces places a company at its Overture place before any rooftop rule,
// only on its street and in its UAT.
func TestOverturePlaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "places.csv")
	if err := os.WriteFile(path, []byte(`name,address,lat,lon
Alfa Dent,Strada Avram Iancu 7,46.7710,23.5840
Beta Auto,Strada Avram Iancu 9,46.7710,23.5840
Gama Design,Strada Avram Iancu 7,46.6500,23.5840
Delta Pizza,Strada Avram Iancu 5,46.7710,23.5840
Epsilon Print,Strada Mihai Bravu 7,46.7710,23.5840
`), 0o644); err != nil {
		t.Fatal(err)
	}
	overturePlaces, err := overture.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, number, rule string
	}{
		{"ALFA DENT S.R.L.", "7", "overture"},
		{"BETA AUTO SRL", "7", "overture"},         // another house number on the street
		{"GAMA DESIGN SRL", "7", "interpolated"},   // in Feleacu, not Cluj-Napoca
		{"DELTA PIZZA SRL", "5", "overture"},       // Overture comes before OSM
		{"EPSILON PRINT SRL", "7", "interpolated"}, // another street
	}
	var companies []repository.Company
	for i, test := range tests {
		companies = append(companies, repository.Company{CUI: int32(i + 1), Name: test.name,
			County: "Cluj", Locality: "Municipiul Cluj-Napoca", Street: "Str. AVRAM IANCU", StreetNumber: test.number})
	}
	resolver := testResolver()
	resolver.overturePlaces = overturePlaces
	companyOutcomes, _ := resolveCompanies(resolver, companies, nil)
	for i, outcome := range companyOutcomes {
		if outcome.placement.RuleName != tests[i].rule {
			t.Errorf("%s: %s (%s), want %s", tests[i].name, outcome.placement.RuleName, outcome.placement.Detail, tests[i].rule)
		}
	}
}

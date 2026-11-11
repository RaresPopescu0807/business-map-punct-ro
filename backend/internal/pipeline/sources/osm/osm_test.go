package osm

import (
	"slices"
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/geo"
)

func TestAssembleRings(t *testing.T) {
	nodePoints := map[int64]geo.Point{
		1: {Lat: 0, Lon: 1}, 2: {Lat: 1, Lon: 1}, 3: {Lat: 1, Lon: 2}, 4: {Lat: 0, Lon: 2},
		5: {Lat: 5, Lon: 5}, 6: {Lat: 6, Lon: 6},
	}
	wayNodeIDs := map[int64][]int64{
		10: {1, 2}, // the square 1-2-3-4 split into ways,
		11: {4, 3}, // one of them reversed
		12: {3, 2}, // and one reversed relative to the chain
		13: {4, 1},
		20: {5, 6},    // an open chain
		30: {9, 1, 9}, // references a node missing from the extract
	}
	rings := assembleRings([]int64{10, 11, 12, 13, 20}, wayNodeIDs, nodePoints)
	if len(rings) != 1 || len(rings[0]) != 5 {
		t.Fatalf("got %d rings (%v); want the closed square, the unclosed chain dropped", len(rings), rings)
	}
	if rings[0][0] != rings[0][4] {
		t.Error("ring is not closed")
	}
	if rings := assembleRings([]int64{30}, wayNodeIDs, nodePoints); len(rings) != 0 {
		t.Errorf("ring with a missing node: %d rings, want it dropped", len(rings))
	}
}

func TestTags(t *testing.T) {
	addresses := addressesFromTags(map[string]string{"addr:housenumber": "12;14", "addr:street": "Strada Florilor", "addr:postcode": "400123"})
	if len(addresses) != 2 || addresses[1].HouseNumber != "14" || addresses[1].StreetName != "Strada Florilor" || addresses[1].Postcode != "400123" {
		t.Errorf("addresses = %+v", addresses)
	}
	otherOSMNames := otherNames(map[string]string{
		"name":        "Bulevardul Regele Ferdinand",
		"old_name":    "Strada Grănicerilor; Strada Victoriei",
		"alt_name":    "Bulevardul Regele Ferdinand", // the name itself
		"old_name:hu": "Határőrök utca",              // another language
	})
	if want := []string{"Strada Grănicerilor", "Strada Victoriei"}; !slices.Equal(otherOSMNames, want) {
		t.Errorf("otherNames = %q, want %q", otherOSMNames, want)
	}
	if got := otherNames(map[string]string{"name": "Strada Tomcsa Sándor", "name:ro": "Strada Insulei"}); !slices.Equal(got, []string{"Strada Insulei"}) {
		t.Errorf("the Romanian name is another name, got %q", got)
	}
	if got := otherNames(map[string]string{"name": "Strada Poienii", "name:hu": "Rét utca"}); !slices.Equal(got, []string{"Rét utca"}) {
		t.Errorf("the Hungarian name is another name, got %q", got)
	}
	if addresses := addressesFromTags(map[string]string{"addr:street": "Strada Cartier Dorobanti 1", "name": "Bloc 6D"}); len(addresses) != 1 || addresses[0].HouseNumber != "" {
		t.Errorf("a building with only a street is one address without a number, got %+v", addresses)
	}
	if addresses := addressesFromTags(map[string]string{"name": "Bloc 6D"}); len(addresses) != 0 {
		t.Errorf("no street, no number: no address, got %+v", addresses)
	}
	if areaName(map[string]string{"amenity": "restaurant", "name": "Carpați"}) != "" {
		t.Error("restaurants are not areas")
	}
	if areaName(map[string]string{"landuse": "industrial", "name": "Tetarom I"}) != "Tetarom I" {
		t.Error("industrial zones are areas")
	}
	if blockKey(map[string]string{"building": "apartments", "name": "Bloc A2"}) != "a2" ||
		blockKey(map[string]string{"name": "Bloc A2"}) != "" {
		t.Error("only buildings named as blocks are blocks")
	}
	if uatKind("town") != address.Oras {
		t.Error("a town is an oraș")
	}
	for _, tt := range []struct {
		tags map[string]string
		want bool
	}{
		{map[string]string{"type": "multipolygon", "place": "village", "name": "Luna de Sus"}, true},
		{map[string]string{"boundary": "administrative", "admin_level": "9", "place": "village", "name": "Bongard"}, true},
		{map[string]string{"boundary": "administrative", "admin_level": "8", "place": "city", "name": "Cluj-Napoca"}, false}, // a whole UAT
		{map[string]string{"type": "multipolygon", "place": "suburb", "name": "Mănăștur"}, false},
		{map[string]string{"type": "multipolygon", "place": "village"}, false},
	} {
		if got := isSettlementArea(tt.tags); got != tt.want {
			t.Errorf("isSettlementArea(%v) = %v, want %v", tt.tags, got, tt.want)
		}
	}
}

func TestStreetNames(t *testing.T) {
	if name, other := streetNames(map[string]string{"name": "Calea Aradului", "ref": "DN69;E671"}); name != "Calea Aradului" || !slices.Equal(other, []string{"DN69", "E671"}) {
		t.Errorf("named road: %q %q", name, other)
	}
	if name, other := streetNames(map[string]string{"ref": "DN 69"}); name != "DN 69" || len(other) != 0 {
		t.Errorf("road named only by its number: %q %q", name, other)
	}
	if name, _ := streetNames(map[string]string{"ref": "M1"}); name != "" {
		t.Errorf("a path's ref is no road number: %q", name)
	}
}

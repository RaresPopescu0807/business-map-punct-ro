package geocode

import (
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

func TestPlace(t *testing.T) {
	floresti := [2]int32{46_745_000, 23_490_000}
	tests := []struct {
		name, locality string
		want           repository.Place
	}{
		{"a city is its own settlement", "Municipiul Cluj-Napoca",
			repository.Place{County: "Cluj", UAT: "Cluj-Napoca", UATKind: int16(address.Municipiu), Settlement: "Cluj-Napoca",
				UATLat: 46_770_000, UATLon: 23_590_000, Lat: 46_770_000, Lon: 23_590_000}},
		{"a village of a commune", "Sat Luna de Sus, Comuna Floreşti",
			repository.Place{County: "Cluj", UAT: "Florești", UATKind: int16(address.Comuna), Settlement: "Luna de Sus",
				UATLat: floresti[0], UATLon: floresti[1], Lat: 46_720_000, Lon: 23_420_000}},
		{"a commune without its village", "Comuna Floreşti",
			repository.Place{County: "Cluj", UAT: "Florești", UATKind: int16(address.Comuna),
				UATLat: floresti[0], UATLon: floresti[1]}},
		{"a locality not found", "***localitatea negasita***", repository.Place{County: "Cluj"}},
	}
	resolver := testResolver()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			companies := []repository.Company{{CUI: 1, County: "Cluj", Locality: tt.locality}}
			resolveCompanies(resolver, companies, nil)
			if got := companies[0].Place; got != tt.want {
				t.Fatalf("place %+v, want %+v", got, tt.want)
			}
		})
	}
}

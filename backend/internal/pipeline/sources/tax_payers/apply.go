package tax_payers

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/sources"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// apply sets each company's ANAF fields from its record. A company without one keeps the
// statement's CAEN code and the register's postal code.
func apply(companies []repository.Company, records map[int32]record) []Addresses {
	stats := applyStats{flagCounts: map[int16]int{}, states: map[string]int{}}
	companyAddresses := make([]Addresses, len(companies))
	for i := range companies {
		company := &companies[i]
		cuiRecord, ok := records[company.CUI]
		if !ok {
			continue
		}
		company.ANAFCheckedOn = cuiRecord.checkedOn
		if !cuiRecord.found() {
			continue
		}
		stats.count(cuiRecord)
		company.ANAFFlags = cuiRecord.flags
		company.VATPeriods = cuiRecord.vatPeriods
		company.Inactive, company.VATOnCollection, company.EFacturaSince = cuiRecord.inactive, cuiRecord.vatOnCollection, cuiRecord.eFacturaSince

		if anafCAEN := sources.FormatCAEN(cuiRecord.caen); anafCAEN != "" {
			stats.caenTaken++
			if anafCAEN != company.CAEN {
				stats.caenChanged++
			}
			company.CAEN = anafCAEN
		}

		seat := cuiRecord.seat.parse(company.Block)
		seat.Postcode = address.ParsePostcode(company.PostalCode)
		if anafPostcode := address.ParsePostcode(cuiRecord.seat.postcode); seat.Postcode == "" && anafPostcode != "" {
			company.PostalCode, seat.Postcode = anafPostcode, anafPostcode
			stats.postcodesAdded++
		}
		companyAddresses[i].Seat = &seat
		if strings.TrimSpace(cuiRecord.domicile.locality) == "" {
			continue
		}
		domicile := cuiRecord.domicile.parse(address.DomicileBlock(cuiRecord.domicileLine))
		domicile.Postcode = address.ParsePostcode(cuiRecord.domicile.postcode)
		if !address.SamePlace(seat, domicile) {
			company.FiscalDomicile = cuiRecord.domicileLine
			companyAddresses[i].FiscalDomicile = &domicile
			stats.domicilesStored++
		}
	}
	stats.print()
	return companyAddresses
}

type applyStats struct {
	found           int
	flagCounts      map[int16]int
	states          map[string]int
	caenTaken       int
	caenChanged     int
	postcodesAdded  int
	domicilesStored int
}

var countedFlags = []struct {
	name string
	flag int16
}{
	{"VAT", repository.ANAFVAT},
	{"inactive", repository.ANAFInactive},
	{"struck off", repository.ANAFStruckOff},
	{"suspended", repository.ANAFSuspended},
	{"winding up", repository.ANAFWindingUp},
	{"not operating normally", repository.ANAFNotOperating},
	{"e-Factura", repository.ANAFEFactura},
	{"VAT on collection", repository.ANAFVATOnCollection},
	{"foreign capital", repository.ANAFForeignCapital},
	{"state capital", repository.ANAFStateCapital},
}

func (stats *applyStats) count(cuiRecord record) {
	stats.found++
	stats.states[cuiRecord.state]++
	for _, counted := range countedFlags {
		if cuiRecord.flags&counted.flag != 0 {
			stats.flagCounts[counted.flag]++
		}
	}
}

func (stats *applyStats) print() {
	if stats.found == 0 {
		return
	}
	percent := func(count int) string { return fmt.Sprintf("%.1f%%", 100*float64(count)/float64(stats.found)) }
	flagShares := make([]string, len(countedFlags))
	for i, counted := range countedFlags {
		flagShares[i] = counted.name + " " + percent(stats.flagCounts[counted.flag])
	}
	fmt.Printf("    of the %d companies ANAF knows: %s\n", stats.found, strings.Join(flagShares, ", "))

	printStates := func(heading string, known bool) {
		states := slices.SortedFunc(maps.Keys(stats.states), func(first, second string) int {
			return cmp.Or(cmp.Compare(stats.states[second], stats.states[first]), cmp.Compare(first, second))
		})
		states = slices.DeleteFunc(states, func(state string) bool { return knownState(state) != known })
		if len(states) == 0 {
			return
		}
		fmt.Println(heading)
		for _, state := range states {
			fmt.Printf("      %-40q %8d\n", state, stats.states[state])
		}
	}
	printStates("    registration states:", true)
	printStates("    unknown registration states, no flag set (add them to stateFlags in sources/tax_payers/records.go):", false)

	fmt.Printf("    activity: ANAF's code taken for %d (%s), %d of them not the statement's; the statement's kept for %d without one\n",
		stats.caenTaken, percent(stats.caenTaken), stats.caenChanged, stats.found-stats.caenTaken)
	fmt.Printf("    postal code: ANAF's six-digit code added for %d companies\n", stats.postcodesAdded)
	fmt.Printf("    fiscal domicile: stored for %d companies (%s), where it is not the seat\n", stats.domicilesStored, percent(stats.domicilesStored))
}

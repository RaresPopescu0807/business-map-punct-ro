package tax_payers

import (
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// taxpayerRow is what the pipeline reads of a row of anaf.taxpayers (see taxpayersQuery).
type taxpayerRow struct {
	CUI               int64  `db:"cui"`
	Found             bool   `db:"found"`
	CheckedOn         string `db:"checked_on"` // YYYY-MM-DD
	Address           string `db:"adresa"`     // the fiscal domicile, with block and flat
	RegistrationState string `db:"stare_inregistrare"`
	CAEN              string `db:"cod_caen"`
	Ownership         string `db:"forma_de_proprietate"` // "PROPR.PRIVATA-CAPITAL PRIVAT STRAIN", ...
	VAT               bool   `db:"scp_tva"`
	VATOnCollection   bool   `db:"status_tva_incasare"`
	Inactive          bool   `db:"status_inactivi"`
	EFactura          bool   `db:"status_ro_e_factura"`

	// YYYY-MM-DD, "" when ANAF gives none: the latest inactivity and VAT on collection.
	InactiveFrom        string `db:"data_inactivare"`
	InactiveTo          string `db:"data_reactivare"`
	EFacturaFrom        string `db:"data_inreg_reg_ro_e_factura"`
	VATOnCollectionFrom string `db:"data_inceput_tva_inc"`
	VATOnCollectionTo   string `db:"data_sfarsit_tva_inc"`

	SeatCounty       string `db:"sdenumire_judet"`
	SeatLocality     string `db:"sdenumire_localitate"`
	SeatStreet       string `db:"sdenumire_strada"`
	SeatNumber       string `db:"snumar_strada"`
	SeatPostcode     string `db:"scod_postal"`
	DomicileCounty   string `db:"ddenumire_judet"`
	DomicileLocality string `db:"ddenumire_localitate"`
	DomicileStreet   string `db:"ddenumire_strada"`
	DomicileNumber   string `db:"dnumar_strada"`
	DomicilePostcode string `db:"dcod_postal"`
}

// record is what the pipeline keeps of ANAF's answer about one company.
type record struct {
	checkedOn       string // YYYY-MM-DD
	flags           int16  // repository.ANAF* bits, 0 for a company ANAF does not know
	state           string // "INREGISTRAT", "RADIERE", ...
	caen            string
	seat, domicile  anafAddress
	domicileLine    string // the fiscal domicile in one line, with the block the fields above lack
	vatPeriods      []repository.DateRange
	inactive        repository.DateRange
	vatOnCollection repository.DateRange
	eFacturaSince   string
}

func (cuiRecord record) found() bool {
	return cuiRecord.flags != 0
}

type anafAddress struct {
	county, locality, street, number, postcode string
}

func (place anafAddress) parse(block string) address.Address {
	return address.ParseANAF(place.county, place.locality, place.street, place.number, block)
}

// newRecord returns the record of a row; the VAT periods are added by readRecords.
func newRecord(row *taxpayerRow) record {
	if !row.Found {
		return record{checkedOn: row.CheckedOn}
	}
	flags, state := classify(row)
	return record{
		checkedOn:       row.CheckedOn,
		flags:           flags,
		state:           state,
		caen:            strings.TrimSpace(row.CAEN),
		seat:            anafAddress{row.SeatCounty, row.SeatLocality, row.SeatStreet, row.SeatNumber, row.SeatPostcode},
		domicile:        anafAddress{row.DomicileCounty, row.DomicileLocality, row.DomicileStreet, row.DomicileNumber, row.DomicilePostcode},
		domicileLine:    strings.TrimSpace(row.Address),
		inactive:        period(row.InactiveFrom, row.InactiveTo),
		vatOnCollection: period(row.VATOnCollectionFrom, row.VATOnCollectionTo),
		eFacturaSince:   row.EFacturaFrom,
	}
}

// period runs from from to to; an end before the start ended an earlier period, so the
// period lasts.
func period(from, to string) repository.DateRange {
	if to < from {
		to = ""
	}
	return repository.DateRange{From: from, To: to}
}

// stateFlags matches registration states by their whole text: "RELUARE ACTIVITATE" ends a
// suspension. A state missing here sets no flag, and the step lists it.
var stateFlags = map[string]int16{
	"INREGISTRAT":                       0,
	"TRANSFER(SOSIRE)":                  0, // moved in from another tax office
	"RELUARE ACTIVITATE":                0,
	"SUSPENDARE ACTIVITATE":             repository.ANAFSuspended,
	"RADIERE":                           repository.ANAFStruckOff,
	"DIZOLVARE FARA LICHIDARE(FUZIUNE)": repository.ANAFWindingUp, // absorbed in a merger
}

func classify(row *taxpayerRow) (flags int16, state string) {
	state, _, _ = strings.Cut(row.RegistrationState, " din data")
	state = strings.TrimSpace(state)
	flags = repository.ANAFFound | stateFlags[state]
	// Wholly or partly: "...AUTOHTON SI STRAIN", "PROPR.MIXTA-DE STAT SI PRIVAT AUTOHTON".
	if strings.Contains(row.Ownership, "STRAIN") {
		flags |= repository.ANAFForeignCapital
	}
	if strings.Contains(row.Ownership, "DE STAT") {
		flags |= repository.ANAFStateCapital
	}
	for _, bit := range []struct {
		set  bool
		flag int16
	}{
		{row.VAT, repository.ANAFVAT},
		{row.Inactive, repository.ANAFInactive},
		{row.EFactura, repository.ANAFEFactura},
		{row.VATOnCollection, repository.ANAFVATOnCollection},
	} {
		if bit.set {
			flags |= bit.flag
		}
	}
	return flags, state
}

func knownState(state string) bool {
	_, known := stateFlags[state]
	return known
}

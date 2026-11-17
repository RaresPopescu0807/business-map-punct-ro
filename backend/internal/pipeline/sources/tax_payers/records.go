package tax_payers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// response is ANAF's answer. The arrays are pointers so that an error message, which has
// neither, is not read as an answer that found nothing.
type response struct {
	Found    *[]taxpayerJSON `json:"found"`
	NotFound *[]number       `json:"notFound"`
}

// taxpayerJSON holds the fields the pipeline uses; the cache keeps the whole answer.
type taxpayerJSON struct {
	General struct {
		CheckedOn         text   `json:"data"`
		CUI               number `json:"cui"`
		Address           text   `json:"adresa"` // the fiscal domicile, with block and flat
		RegistrationState text   `json:"stare_inregistrare"`
		EFactura          flag   `json:"statusRO_e_Factura"`
		CAEN              text   `json:"cod_CAEN"`
	} `json:"date_generale"`
	VAT struct {
		Registered flag `json:"scpTVA"`
	} `json:"inregistrare_scop_Tva"`
	VATOnCollection struct {
		Registered flag `json:"statusTvaIncasare"`
	} `json:"inregistrare_RTVAI"`
	Inactive struct {
		Inactive flag `json:"statusInactivi"`
	} `json:"stare_inactiv"`
	Seat struct {
		County   text `json:"sdenumire_Judet"`
		Locality text `json:"sdenumire_Localitate"`
		Street   text `json:"sdenumire_Strada"`
		Number   text `json:"snumar_Strada"`
		Postcode text `json:"scod_Postal"`
	} `json:"adresa_sediu_social"`
	FiscalDomicile struct {
		County   text `json:"ddenumire_Judet"`
		Locality text `json:"ddenumire_Localitate"`
		Street   text `json:"ddenumire_Strada"`
		Number   text `json:"dnumar_Strada"`
		Postcode text `json:"dcod_Postal"`
	} `json:"adresa_domiciliu_fiscal"`
}

// ANAF sometimes sends a field as another JSON type, or null. These types read what they
// can instead of failing the whole answer.
type (
	text   string
	flag   bool
	number int64
)

func (field *text) UnmarshalJSON(raw []byte) error {
	switch {
	case raw[0] == '"' && bytes.IndexByte(raw, '\\') < 0:
		*field = text(raw[1 : len(raw)-1])
	case raw[0] == '"':
		var decoded string
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return err
		}
		*field = text(decoded)
	case raw[0] == '{' || raw[0] == '[' || string(raw) == "null":
		*field = ""
	default:
		*field = text(raw)
	}
	return nil
}

func (field *flag) UnmarshalJSON(raw []byte) error {
	value := strings.Trim(string(raw), `"`)
	*field = flag(strings.EqualFold(value, "true") || value == "1")
	return nil
}

func (field *number) UnmarshalJSON(raw []byte) error {
	value, _ := strconv.ParseInt(strings.Trim(string(raw), `"`), 10, 64)
	*field = number(value)
	return nil
}

// parseResponse returns the companies an answer found and the CUIs it did not.
func parseResponse(body []byte) ([]taxpayerJSON, []int32, error) {
	var decoded response
	if err := json.Unmarshal(body, &decoded); err != nil || decoded.Found == nil || decoded.NotFound == nil {
		return nil, nil, fmt.Errorf("not an answer: %q", bodyStart(body))
	}
	notFound := make([]int32, len(*decoded.NotFound))
	for i, cui := range *decoded.NotFound {
		notFound[i] = int32(cui)
	}
	return *decoded.Found, notFound, nil
}

func bodyStart(body []byte) string {
	if len(body) > 120 {
		return string(body[:120]) + "..."
	}
	return string(body)
}

// record is what the pipeline keeps of ANAF's answer about one company.
type record struct {
	checkedOn      string // YYYY-MM-DD
	flags          int16  // repository.ANAF* bits, 0 for a company ANAF does not know
	state          string // "INREGISTRAT", "RADIERE", ...
	caen           string
	seat, domicile anafAddress
	domicileLine   string // the fiscal domicile in one line, with the block the fields above lack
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

func newRecord(taxpayer *taxpayerJSON) record {
	flags, state := classify(taxpayer)
	seat, domicile := &taxpayer.Seat, &taxpayer.FiscalDomicile
	return record{
		checkedOn: string(taxpayer.General.CheckedOn),
		flags:     flags,
		state:     state,
		caen:      strings.TrimSpace(string(taxpayer.General.CAEN)),
		seat: anafAddress{
			string(seat.County), string(seat.Locality), string(seat.Street), string(seat.Number), string(seat.Postcode),
		},
		domicile: anafAddress{
			string(domicile.County), string(domicile.Locality), string(domicile.Street), string(domicile.Number), string(domicile.Postcode),
		},
		domicileLine: strings.TrimSpace(string(taxpayer.General.Address)),
	}
}

// answerRecords returns the records of one answer, dated answeredOn when ANAF gives no date,
// as for every company it does not know.
func answerRecords(found []taxpayerJSON, notFound []int32, answeredOn string) map[int32]record {
	records := make(map[int32]record, len(found)+len(notFound))
	for i := range found {
		foundRecord := newRecord(&found[i])
		if foundRecord.checkedOn == "" {
			foundRecord.checkedOn = answeredOn
		}
		records[int32(found[i].General.CUI)] = foundRecord
	}
	for _, cui := range notFound {
		records[cui] = record{checkedOn: answeredOn}
	}
	return records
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

func classify(taxpayer *taxpayerJSON) (flags int16, state string) {
	state, _, _ = strings.Cut(string(taxpayer.General.RegistrationState), " din data")
	state = strings.TrimSpace(state)
	flags = repository.ANAFFound | stateFlags[state]
	for _, bit := range []struct {
		set  flag
		flag int16
	}{
		{taxpayer.VAT.Registered, repository.ANAFVAT},
		{taxpayer.Inactive.Inactive, repository.ANAFInactive},
		{taxpayer.General.EFactura, repository.ANAFEFactura},
		{taxpayer.VATOnCollection.Registered, repository.ANAFVATOnCollection},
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

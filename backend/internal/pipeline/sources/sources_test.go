package sources

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

func writeFile(t *testing.T, directory, name, content string) string {
	t.Helper()
	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const onrcHeader = "\ufeffDENUMIRE^CUI^COD_INMATRICULARE^DATA_INMATRICULARE^EUID^FORMA_JURIDICA^ADR_TARA^ADR_JUDET^ADR_LOCALITATE^ADR_DEN_STRADA^ADR_NR_STRADA^ADR_BLOC^ADR_SCARA^ADR_ETAJ^ADR_APARTAMENT^ADR_COD_POSTAL^ADR_SECTOR^ADR_COMPLETARE^WEB^TARA_FIRMA_MAMA\n"

func TestReadONRC(t *testing.T) {
	path := writeFile(t, t.TempDir(), "od_firme.csv", onrcHeader+
		"LAZA MARIAN PF^0^F40/99/1998^11/03/1998^ROONRC.F40/99/1998^PF^România^Bucureşti^Bucureşti Sectorul 5^Str. MARIN^77^^^^^052591^5^^^\n"+
		"TRANSIDEAL SRL^412052^J40/1116/1991^14/03/1991^ROONRC.J40/1116/1991^srl^România^Bucureşti^Bucureşti Sectorul 5^Str. CAP. IVAN ANGHELACHE^10^M 25^^^32^  64191^5^^^\n"+
		// Moved to Ilfov in 2024: the newer registration is the current seat, whatever the row order.
		"NEW SEAT SRL^3474203^J2024004913234^08/07/2024 00:00:00^ROONRC.J2024004913234^SRL^România^Ilfov^Oraş Otopeni^GEORGE ENESCU^48B^^^^^^0^^^\n"+
		"OLD SEAT SRL^3474203^J40/5594/1992^10/03/1992^ROONRC.J40/5594/1992^SRL^România^Bucureşti^Bucureşti Sectorul 2^Str. TEIUL DOAMNEI^8^^^^^^2^^^\n"+
		"NO FINANCIALS SRL^999^J1/1/2000^01/01/2000^X^SRL^România^Cluj^Municipiul Cluj-Napoca^Str. X^1^^^^^^^^^\n"+
		"SHORT^5\n")

	registrations, stats, err := readONRC(path, func(cui int32) bool { return cui != 999 })
	if err != nil {
		t.Fatal(err)
	}
	if stats.DataRows != 6 || stats.RowsWithoutCUI != 1 || stats.MalformedRows != 1 || stats.RepeatedRegistrations != 1 || stats.MovedRegistrations != 1 {
		t.Errorf("stats = %+v", stats)
	}
	if len(registrations) != 2 {
		t.Fatalf("got %d records, want 2", len(registrations))
	}

	registration := registrations[412052]
	want := onrcRegistration{
		CUI: 412052, Name: "TRANSIDEAL SRL", RegistrationCode: "J40/1116/1991", RegisteredOn: "1991-03-14",
		LegalForm: "SRL", County: "Bucureşti", Locality: "Bucureşti Sectorul 5", Street: "Str. CAP. IVAN ANGHELACHE",
		StreetNumber: "10", Block: "M 25", Apartment: "32", PostalCode: "64191", Sector: 5,
	}
	if registration != want {
		t.Errorf("record = %+v\nwant     %+v", registration, want)
	}
	if movedRegistration := registrations[3474203]; movedRegistration.Name != "NEW SEAT SRL" || movedRegistration.RegisteredOn != "2024-07-08" || movedRegistration.Sector != 0 {
		t.Errorf("repeated registration: kept %+v, want the 2024 one", movedRegistration)
	}
}

func TestReadONRCRejectsUnknownLayout(t *testing.T) {
	path := writeFile(t, t.TempDir(), "od_firme.csv", "DENUMIRE^CUI^ADR_JUDET\nX^1^Cluj\n")
	if _, _, err := readONRC(path, func(int32) bool { return true }); err == nil || !strings.Contains(err.Error(), "ADR_LOCALITATE") {
		t.Errorf("err = %v, want the missing columns listed", err)
	}
}

const onrcDumpHeader = "\ufeffDENUMIRE^CUI^COD_INMATRICULARE^EUID^STARE_FIRMA^ADRESA_COMPLETA^ADR_TARA^ADR_LOCALITATE^ADR_JUDET^ADR_DEN_STRADA^ADR_DEN_NR_STRADA^ADR_BLOC^ADR_SCARA^ADR_ETAJ^ADR_APARTAMENT^ADR_COD_POSTAL^ADR_SECTOR^ADR_COMPLETARE\n"

func TestReadONRCDump(t *testing.T) {
	directory := t.TempDir()
	writeFile(t, directory, "02_3firme_neradiate_cu_sediu_2023-01-07.csv", onrcDumpHeader+
		"NEW SEAT SRL^3474203^J23/1/2022^X^1048,2141^...^România^Oraş Otopeni^Ilfov^GEORGE ENESCU^48B^^^^^^^\n"+
		"PAUSED SRL^412052^J40/1116/1991^X^1074^...^România^Bucureşti Sectorul 5^Bucureşti^CAP. IVAN ANGHELACHE^10^M 25^^^32^64191^5^\n")
	// The struck-off file is read first: the still-registered row wins over a company's old seat.
	writeFile(t, directory, "03_4firme_radiate_cu_sediu_2023-01-07.csv", onrcDumpHeader+
		"OLD SEAT SRL^3474203^J40/5594/1992^X^1084^...^România^Bucureşti Sectorul 2^Bucureşti^TEIUL DOAMNEI^8^^^^^^2^\n"+
		"CLOSED SRL^777^J1/1/2000^X^1084^...^România^Municipiul Cluj-Napoca^Cluj^X^1^^^^^^^\n")
	writeFile(t, directory, "00_1firme_neradiate_fara_sediu_2023-01-07.csv", onrcDumpHeader+"NO SEAT SRL^888^X^X^1048^^^^^^^^^^^^^\n")

	registrations, _, err := readONRCDump(directory, func(cui int32) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(registrations) != 3 {
		t.Fatalf("got %d registrations, want 3: %+v", len(registrations), registrations)
	}
	if moved := registrations[3474203]; moved.Name != "NEW SEAT SRL" || moved.Locality != "Oraş Otopeni" || moved.StreetNumber != "48B" || moved.Flags != 0 {
		t.Errorf("moved company = %+v", moved)
	}
	if paused := registrations[412052]; paused.Flags != repository.ANAFSuspended || paused.Block != "M 25" || paused.Sector != 5 {
		t.Errorf("temporarily inactive company = %+v", paused)
	}
	if closed := registrations[777]; closed.Flags != repository.ANAFStruckOff {
		t.Errorf("struck-off company = %+v", closed)
	}
	if _, _, err := readONRCDump(t.TempDir(), func(int32) bool { return true }); err == nil {
		t.Error("an empty directory read without an error")
	}
}

const anafHeader = "CUI,CAEN,I1,I2,I3,I4,I5,I6,I7,I8,I9,I10,I11,I12,I13,I14,I15,I16,I17,I18,I19,I20\n"

func TestReadFinancials(t *testing.T) {
	directory := t.TempDir()
	writeFile(t, directory, "WEB_UU_AN2025.txt", anafHeader+
		"25629090,111,1254618,1034770,705371,52091,174970,,1321662,,,967726,2200,,1081448,977470,916347,61123,0,34283,0,2\n")
	writeFile(t, directory, "WEB_BL_BS_SL_AN2025.txt", anafHeader+
		"13455578,3109,,,,,,,,,,,,,26687035,,,0,1601698,0,1601698,126\n")
	writeFile(t, directory, "WEB_UU_AN2024.txt", anafHeader+"1,111,,,,,,,,,,,,,1,,,,,1,,9999999\n")
	writeFile(t, directory, "notes.md", "not a statement")

	statementsByYear, err := readFinancialStatements(directory, 0)
	if err != nil {
		t.Fatal(err)
	}
	statements := statementsByYear[2025]
	if len(statementsByYear) != 1 || len(statements) != 2 {
		t.Fatalf("%d years, %d statements for 2025; want only 2025, with 2", len(statementsByYear), len(statements))
	}
	if got := statements[25629090]; got != (financialStatement{CAEN: "0111", Turnover: 1081448, NetProfit: 34283, Employees: 2,
		FixedAssets: 1254618, CurrentAssets: 1034770, Debts: 1321662, Equity: 967726, Revenue: 977470, Expenses: 916347}) {
		t.Errorf("small company = %+v", got)
	}
	if got := statements[13455578]; got != (financialStatement{CAEN: "3109", Turnover: 26687035, NetLoss: 1601698, Employees: 126}) {
		t.Errorf("loss-making company = %+v", got)
	}

	// From 2024 on: both years, and an impossible number of employees counts as none.
	statementsByYear, err = readFinancialStatements(directory, 2024)
	if err != nil {
		t.Fatal(err)
	}
	if got := statementsByYear[2024][1]; len(statementsByYear) != 2 || got != (financialStatement{CAEN: "0111", Turnover: 1, NetProfit: 1}) {
		t.Errorf("%d years, 2024 statement %+v", len(statementsByYear), got)
	}
	if _, err := readFinancialStatements(directory, 2023); err == nil || !strings.Contains(err.Error(), "2023") {
		t.Errorf("err = %v, want the missing year reported", err)
	}
}

func TestReadFinancialsRejectsBadValues(t *testing.T) {
	directory := t.TempDir()
	writeFile(t, directory, "WEB_UU_AN2025.txt", anafHeader+"123,111,,,,,,,,,,,,,12.5,,,,,,,1\n")
	if _, err := readFinancialStatements(directory, 0); err == nil || !strings.Contains(err.Error(), ":2:") {
		t.Errorf("err = %v, want the bad line reported", err)
	}
}

func TestFormatAddress(t *testing.T) {
	tests := []struct {
		registration onrcRegistration
		want         string
	}{
		{onrcRegistration{County: "Bucureşti", Locality: "Bucureşti Sectorul 2", Street: "Sos. COLENTINA", StreetNumber: "2"},
			"Sos. COLENTINA, Nr. 2, Bucureşti Sectorul 2"},
		{onrcRegistration{County: "Cluj", Locality: "Sat Floreşti, Comuna Floreşti", Street: "Str. X", StreetNumber: "1", Block: "A2", Staircase: "B", Floor: "3", Apartment: "10"},
			"Str. X, Nr. 1, Bl. A2, Sc. B, Ap. 10, Sat Floreşti, Comuna Floreşti, Jud. Cluj"},
	}
	for _, tt := range tests {
		if got := formatAddress(tt.registration); got != tt.want {
			t.Errorf("formatAddress = %q, want %q", got, tt.want)
		}
	}
}

func TestCompanySector(t *testing.T) {
	tests := []struct {
		registration onrcRegistration
		want         int16
	}{
		{onrcRegistration{County: "Bucureşti", Locality: "Bucureşti Sectorul 3"}, 3},            // only in the locality
		{onrcRegistration{County: "Bucureşti", Locality: "Bucureşti", Sector: 4}, 4},            // only in the sector field
		{onrcRegistration{County: "Bucureşti", Locality: "Bucureşti Sectorul 2", Sector: 5}, 2}, // the locality wins
		{onrcRegistration{County: "Cluj", Locality: "Municipiul Cluj-Napoca"}, 0},
	}
	for _, tt := range tests {
		if got := newCompany(tt.registration, financialStatement{}, 2025).Sector; got != tt.want {
			t.Errorf("sector of %q, %d = %d, want %d", tt.registration.Locality, tt.registration.Sector, got, tt.want)
		}
	}
}

// TestCompanyYearAddress formats a past year's address only when the dump writes it
// otherwise than today's register.
func TestCompanyYearAddress(t *testing.T) {
	today := onrcRegistration{CUI: 1, County: "Cluj", Locality: "Municipiul Cluj-Napoca", Street: "Str. A", StreetNumber: "1"}
	if got := newCompanyYear(today, today, financialStatement{}, 2022).FullAddress; got != "" {
		t.Errorf("today's address = %q, want none", got)
	}
	moved := today
	moved.Street, moved.Apartment = "Str. B", "4"
	if got, want := newCompanyYear(today, moved, financialStatement{}, 2022).FullAddress, "Str. B, Nr. 1, Ap. 4, Municipiul Cluj-Napoca, Jud. Cluj"; got != want {
		t.Errorf("another address = %q, want %q", got, want)
	}
	moved.Apartment = "mansard\xc4" // a character cut in half
	if got, want := newCompanyYear(today, moved, financialStatement{}, 2022).FullAddress, "Str. B, Nr. 1, Ap. mansard, Municipiul Cluj-Napoca, Jud. Cluj"; got != want {
		t.Errorf("a cut character = %q, want %q", got, want)
	}
}

// TestCompanyYearNameAndCAEN keeps a past year's name only when it is another than today's,
// and the year's CAEN code.
func TestCompanyYearNameAndCAEN(t *testing.T) {
	today := onrcRegistration{CUI: 1, Name: "GEOTOM SIGTECH S.R.L."}
	for name, want := range map[string]string{
		"GEOTOM SIGTECH  SRL":           "",
		"S.C. GEOTOM SIGTECH S.R.L.-D.": "",
		"GEOTOM SIGTECH SA":             "",
		"GEOTOM SIGTECH":                "",
		"GEOTOM SIG TECH SRL":           "", // spaces are punctuation too
		"GEOTOM SRL":                    "GEOTOM SRL",
		"MARIN-COBZAC IRINA PERSOANĂ FIZICĂ AUTORIZATĂ": "MARIN-COBZAC IRINA PERSOANĂ FIZICĂ AUTORIZATĂ",
	} {
		registration := today
		registration.Name = name
		if got := newCompanyYear(today, registration, financialStatement{}, 2022).Name; got != want {
			t.Errorf("%q: name %q, want %q", name, got, want)
		}
	}
	if got := newCompanyYear(today, today, financialStatement{CAEN: "4711"}, 2022).CAEN; got != "4711" {
		t.Errorf("CAEN %q, want the statement's", got)
	}
}

func TestNameKey(t *testing.T) {
	for name, want := range map[string]string{
		"VARTOLOMEI MIHAIL ÎNTREPRINDERE INDIVIDUALĂ": "vartolomeimihail",
		"ORZINED CONS SRL-D":                          "orzinedcons",
		"SC ALFA-BETA S.R.L.":                         "alfabeta",
		"SOCIETATE PE ACTIUNI":                        "",
	} {
		if got := nameKey(name); got != want {
			t.Errorf("nameKey(%q) = %q, want %q", name, got, want)
		}
	}
}

package sources

import (
	"bufio"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// ONRC open data, od_firme.csv: "^"-separated, UTF-8 with BOM, one header row and one
// row per registration. A company that moves its seat to another county is registered
// again by that county's office, so its CUI appears once per registration; the most
// recent registration holds the current seat.
//
// The register's yearly dumps of past years (2021-2024) have the same address columns,
// with the company's state (STARE_FIRMA) but without its legal form and registration
// date, in one file for the companies still registered and one for those struck off.

type onrcRegistration struct {
	CUI              int32
	Name             string
	RegistrationCode string
	RegisteredOn     string // YYYY-MM-DD, "" when missing or unparseable
	LegalForm        string
	County           string
	Locality         string
	Street           string
	StreetNumber     string
	Block            string
	Staircase        string
	Floor            string
	Apartment        string
	PostalCode       string
	Sector           int16 // 1-6 for Bucharest, 0 otherwise
	Flags            int16 // the ANAF* bits of its state, only in the yearly dumps
}

type onrcReadStats struct {
	DataRows              int // data rows read
	MalformedRows         int // rows with fewer fields than the header
	RowsWithoutCUI        int // natural persons and other rows without a valid CUI
	RepeatedRegistrations int // extra registrations of an already-seen CUI
	MovedRegistrations    int // duplicates where the newer registration has a different address
}

// onrcColumns are the od_firme.csv columns the pipeline reads (see headerColumns).
var onrcColumns = []string{
	"DENUMIRE", "CUI", "COD_INMATRICULARE", "DATA_INMATRICULARE", "FORMA_JURIDICA",
	"ADR_JUDET", "ADR_LOCALITATE", "ADR_DEN_STRADA", "ADR_NR_STRADA", "ADR_BLOC",
	"ADR_SCARA", "ADR_ETAJ", "ADR_APARTAMENT", "ADR_COD_POSTAL", "ADR_SECTOR",
}

// onrcDumpColumns are the columns of the yearly dumps the pipeline reads.
var onrcDumpColumns = []string{
	"DENUMIRE", "CUI", "COD_INMATRICULARE", "STARE_FIRMA",
	"ADR_JUDET", "ADR_LOCALITATE", "ADR_DEN_STRADA", "ADR_NR_STRADA", "ADR_BLOC",
	"ADR_SCARA", "ADR_ETAJ", "ADR_APARTAMENT", "ADR_COD_POSTAL", "ADR_SECTOR",
}

// onrcStateFlags are the ANAF* bits of the register's states that stop a company from
// operating normally (see sources/tax_payers for ANAF's own). Insolvency (1139) is not one:
// a company can trade through it.
var onrcStateFlags = map[string]int16{
	"1049": repository.ANAFWindingUp, // dissolution
	"1052": repository.ANAFWindingUp, // liquidation
	"1070": repository.ANAFWindingUp, // bankruptcy
	"1074": repository.ANAFSuspended, // temporarily inactive
	"1084": repository.ANAFStruckOff,
}

// readONRC returns the current registration of every company accepted by keepCUI.
func readONRC(onrcPath string, keepCUI func(cui int32) bool) (map[int32]onrcRegistration, onrcReadStats, error) {
	registrations := make(map[int32]onrcRegistration, 1_000_000)
	var registerStats onrcReadStats
	err := readRegistrations(onrcPath, onrcColumns, keepCUI, registrations, &registerStats)
	return registrations, registerStats, err
}

// readONRCDump returns the registration of every company accepted by keepCUI in the yearly
// dump in directory. The struck-off file is read first, so that a company's row in the
// still-registered one replaces its old registrations.
func readONRCDump(directory string, keepCUI func(cui int32) bool) (map[int32]onrcRegistration, onrcReadStats, error) {
	var registerStats onrcReadStats
	dumpFiles, _ := filepath.Glob(filepath.Join(directory, "*radiate_cu_sediu*.csv"))
	var struckOffFiles, registeredFiles []string
	for _, dumpFile := range dumpFiles {
		if strings.Contains(filepath.Base(dumpFile), "neradiate") {
			registeredFiles = append(registeredFiles, dumpFile)
		} else {
			struckOffFiles = append(struckOffFiles, dumpFile)
		}
	}
	if len(registeredFiles) == 0 {
		return nil, registerStats, fmt.Errorf("%s: no dump of the register (*neradiate_cu_sediu*.csv)", directory)
	}
	registrations := make(map[int32]onrcRegistration, 1_000_000)
	for _, dumpFile := range slices.Concat(struckOffFiles, registeredFiles) {
		if err := readRegistrations(dumpFile, onrcDumpColumns, keepCUI, registrations, &registerStats); err != nil {
			return nil, registerStats, err
		}
	}
	return registrations, registerStats, nil
}

// readRegistrations adds to registrations the rows of onrcPath accepted by keepCUI, a
// company's newest registration replacing an older one.
func readRegistrations(onrcPath string, wantedColumns []string, keepCUI func(cui int32) bool, registrations map[int32]onrcRegistration, registerStats *onrcReadStats) error {
	onrcFile, err := os.Open(onrcPath)
	if err != nil {
		return err
	}
	defer onrcFile.Close()

	scanner := bufio.NewScanner(onrcFile)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	header, err := readHeader(scanner, "^", wantedColumns)
	if err != nil {
		return fmt.Errorf("%s: %w", onrcPath, err)
	}

	for scanner.Scan() {
		rowText := strings.TrimSpace(scanner.Text())
		if rowText == "" {
			continue
		}
		registerStats.DataRows++

		rowFields := strings.Split(rowText, "^")
		if len(rowFields) < header.minFieldCount {
			registerStats.MalformedRows++
			continue
		}
		columnValue := func(columnName string) string { return header.columnValue(rowFields, columnName) }

		cui, err := strconv.ParseInt(columnValue("CUI"), 10, 64)
		if err != nil || cui <= 0 || cui > math.MaxInt32 {
			registerStats.RowsWithoutCUI++
			continue
		}
		if !keepCUI(int32(cui)) {
			continue
		}

		registration := onrcRegistration{
			CUI:              int32(cui),
			Name:             columnValue("DENUMIRE"),
			RegistrationCode: columnValue("COD_INMATRICULARE"),
			RegisteredOn:     parseONRCDate(columnValue("DATA_INMATRICULARE")),
			LegalForm:        strings.ToUpper(columnValue("FORMA_JURIDICA")),
			County:           columnValue("ADR_JUDET"),
			Locality:         columnValue("ADR_LOCALITATE"),
			Street:           columnValue("ADR_DEN_STRADA"),
			StreetNumber:     columnValue("ADR_NR_STRADA"),
			Block:            columnValue("ADR_BLOC"),
			Staircase:        columnValue("ADR_SCARA"),
			Floor:            columnValue("ADR_ETAJ"),
			Apartment:        columnValue("ADR_APARTAMENT"),
			PostalCode:       columnValue("ADR_COD_POSTAL"),
			Sector:           parseSector(columnValue("ADR_SECTOR")),
			Flags:            parseONRCState(columnValue("STARE_FIRMA")),
		}

		if previousRegistration, seen := registrations[registration.CUI]; seen {
			registerStats.RepeatedRegistrations++
			if registration.County != previousRegistration.County || registration.Locality != previousRegistration.Locality || registration.Street != previousRegistration.Street || registration.StreetNumber != previousRegistration.StreetNumber {
				registerStats.MovedRegistrations++
			}
			// ISO dates compare chronologically as strings; on a tie the later row wins.
			if registration.RegisteredOn < previousRegistration.RegisteredOn {
				continue
			}
		}
		registrations[registration.CUI] = registration
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("%s: %w", onrcPath, err)
	}
	return nil
}

// parseONRCState returns the ANAF* bits of a STARE_FIRMA, one code or several ("1048,2141").
func parseONRCState(stateCodes string) (flags int16) {
	for _, stateCode := range strings.Split(stateCodes, ",") {
		flags |= onrcStateFlags[strings.TrimSpace(stateCode)]
	}
	return flags
}

// parseONRCDate converts "13/02/1991" or "13/02/1991 00:00:00" to "1991-02-13".
func parseONRCDate(registerDate string) string {
	datePart, _, _ := strings.Cut(registerDate, " ")
	parsedDate, err := time.Parse("02/01/2006", datePart)
	if err != nil {
		return ""
	}
	return parsedDate.Format(time.DateOnly)
}

// parseSector keeps only valid Bucharest sectors; the export also contains 0 and 7.
func parseSector(registerSector string) int16 {
	sector, err := strconv.Atoi(registerSector)
	if err != nil || sector < 1 || sector > 6 {
		return 0
	}
	return int16(sector)
}

// headerColumns locates the columns a reader needs by their names in the header row, so that a
// reordered export fails loudly instead of silently shifting every field.
type headerColumns struct {
	positionOf    map[string]int // position of each column
	minFieldCount int            // fields a row needs to hold every column
}

// renamedColumns are the current names of columns that older exports name otherwise.
var renamedColumns = map[string]string{"ADR_DEN_NR_STRADA": "ADR_NR_STRADA"}

// readHeader reads the header row of an export split by separator, which may start with a byte
// order mark, and finds the wanted columns in it.
func readHeader(scanner *bufio.Scanner, separator string, wantedColumns []string) (headerColumns, error) {
	if !scanner.Scan() {
		return headerColumns{}, errors.New("missing header row")
	}
	headerPositions := make(map[string]int)
	for i, columnName := range strings.Split(strings.TrimPrefix(scanner.Text(), "\ufeff"), separator) {
		columnName = strings.TrimSpace(columnName)
		if currentName, renamed := renamedColumns[columnName]; renamed {
			columnName = currentName
		}
		headerPositions[columnName] = i
	}
	header := headerColumns{positionOf: make(map[string]int, len(wantedColumns))}
	var missingColumns []string
	for _, columnName := range wantedColumns {
		i, ok := headerPositions[columnName]
		if !ok {
			missingColumns = append(missingColumns, columnName)
			continue
		}
		header.positionOf[columnName] = i
		header.minFieldCount = max(header.minFieldCount, i+1)
	}
	if len(missingColumns) > 0 {
		return headerColumns{}, fmt.Errorf("header is missing columns %v", missingColumns)
	}
	return header, nil
}

// columnValue returns the trimmed value of the named column in a row of at least
// minFieldCount fields, "" when the layout has no such column.
func (header headerColumns) columnValue(rowFields []string, columnName string) string {
	position, ok := header.positionOf[columnName]
	if !ok {
		return ""
	}
	return strings.TrimSpace(rowFields[position])
}

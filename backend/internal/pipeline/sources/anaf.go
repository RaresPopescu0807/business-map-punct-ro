package sources

import (
	"bufio"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ANAF open data: annual financial statements, one comma-separated file per reporting
// format (e.g. WEB_UU_AN2025.txt, WEB_BL_BS_SL_AN2025.txt), all with the header
// CUI,CAEN,I1..I20. The indicators the map uses are:
//
//	I1 fixed assets, I2 current assets, I7 debts, I10 equity, I13 net turnover,
//	I14 total revenue, I15 total expenses, I18 net profit, I19 net loss,
//	I20 average number of employees.
//
// The reporting year comes from the "AN<year>" part of the file name.

type financialStatement struct {
	CAEN          string // 4-digit activity code, "" when missing
	Turnover      int64
	NetProfit     int64
	NetLoss       int64
	Employees     int32
	FixedAssets   int64
	CurrentAssets int64
	Debts         int64
	Equity        int64
	Revenue       int64
	Expenses      int64
}

var anafColumns = []string{"CUI", "CAEN", "I1", "I2", "I7", "I10", "I13", "I14", "I15", "I18", "I19", "I20"}

var anafYearPattern = regexp.MustCompile(`AN(\d{4})`)

// maxEmployees is more than any company has: a statement that reports more was typed in
// wrong (9999999, 777777777777777), and counts as reporting none.
const maxEmployees = 1_000_000

// readFinancialStatements loads every statement of each year in directory from firstYear
// to the most recent; firstYear 0 loads only the most recent.
func readFinancialStatements(directory string, firstYear int16) (map[int16]map[int32]financialStatement, error) {
	filesByYear, err := statementFilesByYear(directory)
	if err != nil {
		return nil, err
	}
	latestYear := slices.Max(slices.Collect(maps.Keys(filesByYear)))
	if firstYear == 0 {
		firstYear = latestYear
	}
	statementsByYear := map[int16]map[int32]financialStatement{}
	for year := firstYear; year <= latestYear; year++ {
		if len(filesByYear[year]) == 0 {
			return nil, fmt.Errorf("%s: no financial statements for %d", directory, year)
		}
		statements := make(map[int32]financialStatement, 1_000_000)
		for _, statementFile := range filesByYear[year] {
			if err := readStatementFile(statementFile, statements); err != nil {
				return nil, err
			}
		}
		statementsByYear[year] = statements
	}
	return statementsByYear, nil
}

// statementFilesByYear returns the statement files in directory by year, each year's sorted.
func statementFilesByYear(directory string) (map[int16][]string, error) {
	directoryEntries, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}
	filesByYear := map[int16][]string{}
	for _, directoryEntry := range directoryEntries {
		extension := strings.ToLower(filepath.Ext(directoryEntry.Name()))
		if directoryEntry.IsDir() || (extension != ".txt" && extension != ".csv") {
			continue
		}
		yearMatch := anafYearPattern.FindStringSubmatch(strings.ToUpper(directoryEntry.Name()))
		if yearMatch == nil {
			continue
		}
		year, _ := strconv.Atoi(yearMatch[1])
		filesByYear[int16(year)] = append(filesByYear[int16(year)], filepath.Join(directory, directoryEntry.Name()))
	}
	if len(filesByYear) == 0 {
		return nil, fmt.Errorf("%s: no financial statement files named like *AN<year>.txt", directory)
	}
	for _, yearFiles := range filesByYear {
		slices.Sort(yearFiles)
	}
	return filesByYear, nil
}

func readStatementFile(statementPath string, statements map[int32]financialStatement) error {
	openedFile, err := os.Open(statementPath)
	if err != nil {
		return err
	}
	defer openedFile.Close()

	scanner := bufio.NewScanner(openedFile)
	header, err := readHeader(scanner, ",", anafColumns)
	if err != nil {
		return fmt.Errorf("%s: %w", statementPath, err)
	}
	for lineNumber := 2; scanner.Scan(); lineNumber++ {
		rowText := strings.TrimSpace(scanner.Text())
		if rowText == "" {
			continue
		}
		cui, statement, err := parseStatement(strings.Split(rowText, ","), header)
		if err != nil {
			return fmt.Errorf("%s:%d: %w", statementPath, lineNumber, err)
		}
		if _, duplicate := statements[cui]; duplicate {
			return fmt.Errorf("%s:%d: CUI %d already has a statement in another file", statementPath, lineNumber, cui)
		}
		statements[cui] = statement
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("%s: %w", statementPath, err)
	}
	return nil
}

// parseStatement reads the CUI and the financial statement from the fields of one row. Empty
// indicators count as 0.
func parseStatement(rowFields []string, header headerColumns) (int32, financialStatement, error) {
	if len(rowFields) < header.minFieldCount {
		return 0, financialStatement{}, fmt.Errorf("%d fields, want at least %d", len(rowFields), header.minFieldCount)
	}
	// indicatorNumber returns 0 once a column has failed to parse, so that err holds the first failure.
	var err error
	indicatorNumber := func(columnName string) int64 {
		columnText := header.columnValue(rowFields, columnName)
		if err != nil || columnText == "" {
			return 0
		}
		var parsedNumber int64
		parsedNumber, err = strconv.ParseInt(columnText, 10, 64)
		return parsedNumber
	}

	cui := indicatorNumber("CUI")
	if err != nil || cui <= 0 || cui > math.MaxInt32 {
		return 0, financialStatement{}, fmt.Errorf("invalid CUI %q", rowFields[header.positionOf["CUI"]])
	}
	statement := financialStatement{
		CAEN:          FormatCAEN(header.columnValue(rowFields, "CAEN")),
		Turnover:      indicatorNumber("I13"),
		NetProfit:     indicatorNumber("I18"),
		NetLoss:       indicatorNumber("I19"),
		FixedAssets:   indicatorNumber("I1"),
		CurrentAssets: indicatorNumber("I2"),
		Debts:         indicatorNumber("I7"),
		Equity:        indicatorNumber("I10"),
		Revenue:       indicatorNumber("I14"),
		Expenses:      indicatorNumber("I15"),
	}
	if employees := indicatorNumber("I20"); employees <= maxEmployees {
		statement.Employees = int32(employees)
	}
	if err != nil {
		return 0, financialStatement{}, err
	}
	return int32(cui), statement, nil
}

// FormatCAEN restores the leading zeros ANAF drops from numeric codes (111 -> 0111), in the
// financial statements and in its taxpayer service alike.
func FormatCAEN(anafCAEN string) string {
	if numericCAEN, err := strconv.Atoi(anafCAEN); err == nil && len(anafCAEN) < 4 {
		return fmt.Sprintf("%04d", numericCAEN)
	}
	return anafCAEN
}

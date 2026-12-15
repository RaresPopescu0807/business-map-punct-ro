package geocode

import (
	"bufio"
	"cmp"
	"encoding/csv"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/pipeline/geocode/placement_rules"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/repository"
)

// outcome is the result of geocoding one company.
type outcome struct {
	company   *repository.Company
	placement placement_rules.Placement
	source    Source
}

type outcomes []outcome

func (outcomes outcomes) printSummary() {
	countByPrecision := map[placement_rules.Precision]int{}
	countByRule := map[string]int{}
	for _, outcome := range outcomes {
		countByPrecision[outcome.placement.Precision]++
		countByRule[outcome.placement.RuleName]++
	}
	percent := func(companyCount int) float64 { return 100 * float64(companyCount) / float64(len(outcomes)) }

	fmt.Println("    by precision:")
	for precision := placement_rules.Overture; precision <= placement_rules.LocalityOnly; precision++ {
		fmt.Printf("      %-12s %8d  %5.1f%%\n", precision, countByPrecision[precision], percent(countByPrecision[precision]))
	}
	fmt.Printf("      %-12s %8d  %5.1f%%\n", placement_rules.Unresolved, countByPrecision[placement_rules.Unresolved], percent(countByPrecision[placement_rules.Unresolved]))

	fmt.Println("    by rule:")
	ruleNames := slices.SortedFunc(maps.Keys(countByRule), func(firstRule, secondRule string) int {
		return cmp.Compare(countByRule[secondRule], countByRule[firstRule])
	})
	for _, ruleName := range ruleNames {
		fmt.Printf("      %-36s %8d  %5.1f%%\n", ruleName, countByRule[ruleName], percent(countByRule[ruleName]))
	}

}

// writeCSV writes one row per company: where it was placed, by which rule, and from which address.
func (outcomes outcomes) writeCSV(reportPath string) error {
	reportFile, err := os.Create(reportPath)
	if err != nil {
		return fmt.Errorf("create report: %w", err)
	}
	defer reportFile.Close()
	bufferedFile := bufio.NewWriterSize(reportFile, 1<<20)
	csvWriter := csv.NewWriter(bufferedFile)
	_ = csvWriter.Write([]string{"cui", "precision", "rule", "latitude", "longitude", "detail",
		"judet", "localitate", "strada", "numar", "bloc", "source"})
	formatCoordinate := func(degrees float64) string { return strconv.FormatFloat(degrees, 'f', 6, 64) }
	for _, outcome := range outcomes {
		company, placement := outcome.company, outcome.placement
		_ = csvWriter.Write([]string{
			strconv.Itoa(int(company.CUI)), placement.Precision.String(), placement.RuleName,
			formatCoordinate(placement.Point.Lat), formatCoordinate(placement.Point.Lon), placement.Detail,
			company.County, company.Locality, company.Street, company.StreetNumber, company.Block, outcome.source.String(),
		})
	}
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return bufferedFile.Flush()
}

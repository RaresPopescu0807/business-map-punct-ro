package address

import (
	"regexp"
	"strconv"
	"strings"
)

// Number is a normalized house number.
type Number struct {
	// Key identifies the exact house: "12", "12a", "12-14", "12/1". Empty when the field
	// holds no house number ("FN", "-", "KM 5", a block name).
	Key string
	// Value is the first numeric part, used for interpolation; 0 when Key is empty.
	Value int
	// Kilometres is the kilometre marker given instead of a house number, on a road
	// ("KM 6+625" is 6.625); 0 for none.
	Kilometres float64
}

// kilometrePattern reads a kilometre marker and its metres: "KM 6+625", "Km.7", "KM 3,2".
var kilometrePattern = regexp.MustCompile(`(?i)\bkm\.?\s*(\d+)(?:\s*(\+|[,.])\s*(\d+))?`)

// parseKilometres returns the first kilometre marker in text, 0 when there is none.
func parseKilometres(text string) float64 {
	marker := kilometrePattern.FindStringSubmatch(text)
	if marker == nil {
		return 0
	}
	kilometres, _ := strconv.ParseFloat(marker[1], 64)
	switch marker[2] {
	case "+": // metres
		metres, _ := strconv.ParseFloat(marker[3], 64)
		kilometres += metres / 1000
	case ",", ".": // a decimal
		fraction, _ := strconv.ParseFloat("0."+marker[3], 64)
		kilometres += fraction
	}
	return kilometres
}

// numberPattern reads a leading house number with an optional letter suffix ("12 A",
// "12/A", "12bis") and an optional range end ("12-14") or sub-number ("12/1"). Anything
// after that ("12, et. 3", "66 si 68") is ignored.
var numberPattern = regexp.MustCompile(`^(\d+)(?:\s*[./-]?\s*([a-z]|bis)\b)?(?:\s*-\s*(\d{1,4}[a-z]?)\b|\s*/\s*(\d{1,3})\b)?`)

// numberLabel is a "nr." written in front of the number.
var numberLabel = regexp.MustCompile(`^(nr|numar)\b[.\s]*`)

func ParseNumber(rawNumber string) Number {
	cleanedNumber := numberLabel.ReplaceAllString(strings.ToLower(strings.TrimSpace(stripDiacritics(rawNumber))), "")
	numberParts := numberPattern.FindStringSubmatch(cleanedNumber)
	if numberParts == nil || len(numberParts[1]) > 4 {
		return Number{}
	}
	numberValue, _ := strconv.Atoi(numberParts[1])
	if numberValue == 0 {
		return Number{}
	}
	numberKey := strconv.Itoa(numberValue) + numberParts[2]
	switch {
	case numberParts[3] != "":
		numberKey += "-" + numberParts[3]
	case numberParts[4] != "":
		numberKey += "/" + numberParts[4]
	}
	return Number{Key: numberKey, Value: numberValue}
}

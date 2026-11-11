package address

import (
	"regexp"
	"strconv"
)

// Numbered streets (Sulina's, and those of many new quarters and villages) are written
// with a roman numeral, a number or an ordinal word, with or without the ordinal's article
// and ending: the register writes "a II-a", "A 2-A", "a-II-a", "Str. I-a" or "AI-A", OSM
// "Strada 2" or "Strada II". Their name key is the number, in digits, alike on both sides.

// romanNumeral matches the numerals from I to XXXIX (cleaned).
var romanNumeral = regexp.MustCompile(`^x{0,3}(ix|iv|v?i{0,3})$`)

// numeralWords are numerals that are also words: written alone, without the ordinal's
// article, they are the word (VII, "vii", is Strada Viilor, the vineyards).
var numeralWords = map[string]bool{"vii": true}

// ordinalWords are the ordinals written out, feminine ("a doua") and masculine ("al
// doilea"), cleaned, each mapped to its number. Except for "first" ("Strada Prima"), they
// count only after the article: "Strada Nouă" is the New Street, "Strada a Noua" the
// ninth. Neither the register nor OSM writes a street's ordinal as a word past ten (in
// 2026 neither writes one at all); higher numbers come as digits or Roman numerals.
var ordinalWords = newSynonyms(map[string][]string{
	"1":  {"prima", "intaia", "intai", "intaiul"},
	"2":  {"doua", "doilea"},
	"3":  {"treia", "treilea"},
	"4":  {"patra", "patrulea"},
	"5":  {"cincea", "cincilea"},
	"6":  {"sasea", "saselea"},
	"7":  {"saptea", "saptelea"},
	"8":  {"opta", "optulea"},
	"9":  {"noua", "noualea"},
	"10": {"zecea", "zecelea"},
})

// ordinalName returns the number a street name made of an ordinal alone stands for, in
// digits ("2" for A II-A), and false for any other name: an ordinal followed by more
// words ("1 Mai", "Carol I") is a name, not a number.
func ordinalName(streetTokens []string) (string, bool) {
	// "AI-A": the article run into the numeral.
	if len(streetTokens) == 2 && streetTokens[1] == "a" && len(streetTokens[0]) > 1 && streetTokens[0][0] == 'a' && romanNumeral.MatchString(streetTokens[0][1:]) {
		streetTokens = []string{"a", streetTokens[0][1:], "a"}
	}
	hasArticle := len(streetTokens) > 1 && (streetTokens[0] == "a" || streetTokens[0] == "al")
	if hasArticle {
		streetTokens = streetTokens[1:]
	}
	hasEnding := len(streetTokens) == 2 && (streetTokens[1] == "a" || streetTokens[1] == "lea")
	if hasEnding {
		streetTokens = streetTokens[:1]
	}
	if len(streetTokens) != 1 {
		return "", false
	}
	switch ordinalToken := streetTokens[0]; {
	case ordinalToken == "":
		return "", false
	case isDigits(ordinalToken) && len(ordinalToken) <= 3:
		ordinalNumber, _ := strconv.Atoi(ordinalToken)
		return strconv.Itoa(ordinalNumber), ordinalNumber > 0
	case romanNumeral.MatchString(ordinalToken):
		return strconv.Itoa(romanValue(ordinalToken)), hasArticle || hasEnding || !numeralWords[ordinalToken]
	default:
		ordinalNumber, ok := ordinalWords[ordinalToken]
		return ordinalNumber, ok && (hasArticle || ordinalNumber == "1")
	}
}

// romanValue is the value of a numeral romanNumeral matches.
func romanValue(numeral string) int {
	letterValues := map[byte]int{'i': 1, 'v': 5, 'x': 10}
	total := 0
	for i := range len(numeral) {
		letterValue := letterValues[numeral[i]]
		if i+1 < len(numeral) && letterValues[numeral[i+1]] > letterValue {
			letterValue = -letterValue
		}
		total += letterValue
	}
	return total
}

// withOrdinalName turns a name made of an ordinal alone into its number (see ordinalName).
func withOrdinalName(streetTokens []string) []string {
	if ordinalNumber, ok := ordinalName(streetTokens); ok {
		return []string{ordinalNumber}
	}
	return streetTokens
}

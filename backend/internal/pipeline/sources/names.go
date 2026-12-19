package sources

import (
	"strings"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/address"
)

// legalFormWords and legalFormPhrases are the legal forms nameKey leaves out, cleaned
// (address.Clean) and without dots.
var legalFormWords = map[string]bool{"sc": true, "srl": true, "srld": true, "sa": true, "snc": true, "scs": true,
	"sca": true, "pfa": true, "pf": true, "ii": true, "if": true, "ra": true}

var legalFormPhrases = []string{"persoana fizica autorizata", "intreprindere individuala", "intreprindere familiala",
	"societate cu raspundere limitata", "societate pe actiuni"}

// nameKey is a company's name without case, diacritics, punctuation, spaces and legal form:
// "S.C. GEOTOM  SIGTECH S.R.L.-D." -> "geotomsigtech".
func nameKey(name string) string {
	cleaned := " " + address.Clean(strings.ReplaceAll(name, ".", "")) + " "
	for _, phrase := range legalFormPhrases {
		cleaned = strings.ReplaceAll(cleaned, " "+phrase+" ", " ")
	}
	var key strings.Builder
	words := strings.Fields(cleaned)
	for i, word := range words {
		if !legalFormWords[word] && !(word == "d" && i > 0 && words[i-1] == "srl") { // SRL-D
			key.WriteString(word)
		}
	}
	return key.String()
}

// sameName reports whether two names of a company are one name written two ways, such as
// "ALFA SRL" and "ALFA S.R.L.", or one name with two legal forms ("ALFA SRL", "ALFA SA").
func sameName(first, second string) bool {
	return first == second || nameKey(first) == nameKey(second)
}

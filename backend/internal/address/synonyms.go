package address

import (
	"fmt"
	"strings"
)

// synonyms map the different spellings of words that mean the same thing to one
// canonical word: "bulevardul", "bd" and "b dul" are all "bulevard". A spelling is
// cleaned (see Clean) and can be several words.
type synonyms map[string]string

// newSynonyms builds synonyms from spellingsOf, which lists each canonical word's spellings. It
// panics when a spelling is listed under two canonical words, which would make the
// result depend on map order.
func newSynonyms(spellingsOf map[string][]string) synonyms {
	synonymTable := synonyms{}
	for canonical, canonicalSpellings := range spellingsOf {
		for _, spelling := range canonicalSpellings {
			if otherCanonical, ok := synonymTable[spelling]; ok && otherCanonical != canonical {
				panic(fmt.Sprintf("address: %q is a spelling of both %q and %q", spelling, otherCanonical, canonical))
			}
			synonymTable[spelling] = canonical
		}
	}
	return synonymTable
}

// cutPrefix removes the longest spelling at the start of cleanedTokens and returns the
// tokens left after it and its canonical word: the tokens of "B-dul Unirii" give "unirii"
// and "bulevard". Longest first, so "Zona Industrială Vest" leaves "vest", not
// "industriala vest". ok is false, and cleanedTokens are returned unchanged, when they do
// not start with a spelling.
func (synonymTable synonyms) cutPrefix(cleanedTokens []string) (afterSpelling []string, canonical string, ok bool) {
	for spellingTokenCount := len(cleanedTokens); spellingTokenCount >= 1; spellingTokenCount-- {
		if canonicalWord, isSpelling := synonymTable[strings.Join(cleanedTokens[:spellingTokenCount], " ")]; isSpelling {
			return cleanedTokens[spellingTokenCount:], canonicalWord, true
		}
	}
	return cleanedTokens, "", false
}

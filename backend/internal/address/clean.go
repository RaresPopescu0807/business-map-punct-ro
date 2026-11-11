// Package address parses Romanian postal addresses as written in the ONRC register and
// in OpenStreetMap into normalized parts, so that both sides can be compared with plain
// string keys.
//
// clean.go turns text into cleaned words, street.go, locality.go, number.go and address.go
// parse the parts of an address, names.go and ordinal.go hold the spellings names are
// written in, and compare.go the ways two names may differ and still be the same.
package address

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Transformers keep state between calls, so each goroutine takes its own from the pool.
var diacriticStrippers = sync.Pool{New: func() any {
	return transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
}}

// Clean lowercases text, removes diacritics (both the cedilla and the comma-below forms of
// ş and ţ), turns punctuation into spaces and collapses whitespace:
// "Str. GEN. Ştefan-cel-Mare" -> "str gen stefan cel mare".
func Clean(text string) string {
	return strings.Join(strings.FieldsFunc(stripDiacritics(strings.ToLower(text)), func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char)
	}), " ")
}

func stripDiacritics(text string) string {
	ascii := true
	for i := 0; i < len(text) && ascii; i++ {
		ascii = text[i] < utf8.RuneSelf
	}
	if ascii {
		return text
	}
	transformer := diacriticStrippers.Get().(transform.Transformer)
	defer diacriticStrippers.Put(transformer)
	stripped, _, err := transform.String(transformer, text)
	if err != nil {
		return text
	}
	return stripped
}

// isLetters reports whether a cleaned word is made of the letters a-z alone: no digit
// ("12a") and no letter outside the Latin alphabet.
func isLetters(word string) bool {
	return !strings.ContainsFunc(word, func(char rune) bool { return char < 'a' || char > 'z' })
}

// isVowel reports whether a byte of a cleaned word is a vowel.
func isVowel(letter byte) bool { return strings.IndexByte("aeiou", letter) >= 0 }

// isNumeral reports whether a cleaned word is a number ("1", "1989", "12a") or a Roman
// numeral ("iv").
func isNumeral(word string) bool {
	return '0' <= word[0] && word[0] <= '9' || romanNumeral.MatchString(word)
}

package address

import (
	"regexp"
	"slices"
	"strings"
)

// The ways the register and OSM write one street name differently. Some turn a name key
// into the keys of its other spellings (Fold, the forms), which the places index files
// streets under; the others compare two names word by word.

// Fold returns a lossy key for a name, under which different spellings of the same name
// come out equal. It is a fallback for when exact keys find nothing, since it also merges
// some names that are different.
//
// Each letter word is folded on its own (see foldWord). Then the letter words between
// two numerals are joined into one, so a name written as one word, as several words or
// as dotted initials gives the same key: COSTA-FORU / Costaforu, C.F.R. / CFR. Numerals
// stay as they are and keep their place, because "a IV-a" / "a V-a" and "1 Mai" /
// "13 Mai" are different streets:
//
//	Fold("Gheorghe Costa-Foru") == Fold("Gheorghe Costaforu") == "gheorghecostaforu"
//	Fold("Strada a IV-a") == "stradaa iv a"
func Fold(rawName string) string {
	var foldedTokens []string
	joining := false // the last folded token is letter words, which the next letter word joins
	for _, cleanedWord := range strings.Fields(Clean(rawName)) {
		switch {
		case isNumeral(cleanedWord):
			foldedTokens = append(foldedTokens, cleanedWord)
			joining = false
		case joining:
			foldedTokens[len(foldedTokens)-1] += foldWord(cleanedWord)
		default:
			foldedTokens = append(foldedTokens, foldWord(cleanedWord))
			joining = true
		}
	}
	return strings.Join(foldedTokens, " ")
}

// foldWord rewrites one cleaned word the way Fold compares it. First it replaces each
// spelling variant with its common form (see spellingVariants). Then it writes each run
// of a repeated letter once: Roșiorii / Roşiori, Moruzzi / Moruzi. This happens inside a
// single word only, before Fold joins the words, so F FERME and Ferme E stay apart.
func foldWord(cleanedWord string) string {
	var folded strings.Builder
	var lastChar rune
	for _, char := range spellingVariants.Replace(cleanedWord) {
		if char != lastChar {
			folded.WriteRune(char)
		}
		lastChar = char
	}
	return folded.String()
}

// spellingVariants are the different ways the register and OSM write the same sound,
// each mapped to the one form that Fold uses.
var spellingVariants = strings.NewReplacer(
	// Transliterated names.
	"ks", "x", // ALEKSANDR / Alexandr
	"k", "c", // STOIKA / Stoica
	"th", "t", // Theodorini / TEODORINI
	// The 1993 spelling reform changed "î" inside words to "â" (CÎMPULUI / Câmpului).
	// Clean turns these into "i" and "a" and loses which "i" used to be an "î", so every
	// "i" is folded to "a".
	"i", "a", // todo this is dumm, should only fold î to â, so should change the approach
)

// minEForILetters is the shortest word in which "e" for "i" is a spelling of one name
// (NICHITA / Nechita); in shorter words the two letters often tell names apart.
const minEForILetters = 7

// EForI returns a name key (see NormalizeName) with "e" written "i" in its words of
// minEForILetters or more, and in the genitive ending "-ei" of shorter words of five
// letters or more (PIEŢII is
// Strada Pieței), none when it has no such word: Nechita gives Nichita. Compared with
// another name's key, it matches names that differ only by that, on one side.
func EForI(nameKey string) []string {
	keyWords := strings.Fields(nameKey)
	changed := false
	for i, keyWord := range keyWords {
		switch {
		case len(keyWord) >= minEForILetters && strings.Contains(keyWord, "e"):
			keyWords[i] = strings.ReplaceAll(keyWord, "e", "i")
			changed = true
		case len(keyWord) >= 5 && strings.HasSuffix(keyWord, "ei"):
			keyWords[i] = strings.TrimSuffix(keyWord, "ei") + "ii"
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return []string{strings.Join(keyWords, " ")}
}

// glideI is an "i" between a vowel and "e", which the spelling before 1953 often left
// out: EVREESC for Evreiesc, BUZOENI for Buzoieni, PLOEŞTI for Ploiești.
var glideI = regexp.MustCompile(`([aeou])i(e)`)

// WithoutGlideI returns a name key (see NormalizeName) without the glide "i" of its words
// (see glideI), none when it has none. Compared with another name's key, it matches names
// that differ only by that, on one side.
func WithoutGlideI(nameKey string) []string {
	withoutGlide := glideI.ReplaceAllString(nameKey, "$1$2")
	if withoutGlide == nameKey {
		return nil
	}
	return []string{withoutGlide}
}

// DropLastLetter returns a name key (see NormalizeName) with the last letter of one word
// dropped, once for each word of five letters or more. Comparing these forms with another
// name's key matches a final letter added or dropped, as registers often do: POMPEI for
// Pompeiu, MIHAIL for Mihai. It works on the key rather than on Fold, whose merged letters
// would make names two letters apart look one letter apart (Brezoian, Brezoi). A letter
// inside a word is not dropped: names that differ there are usually different streets
// (Brizei, Brazdei).
func DropLastLetter(nameKey string) []string {
	keyWords := strings.Fields(nameKey)
	var forms []string
	for i, keyWord := range keyWords {
		if len(keyWord) >= 5 && isLetters(keyWord) {
			forms = append(forms, withWord(keyWords, i, keyWord[:len(keyWord)-1]))
		}
	}
	return forms
}

// minLetterInsideLetters is the shortest word in which a letter added or dropped inside is
// taken for a slip (NEGEL for Niegel): in shorter words it is too often another name.
const minLetterInsideLetters = 6

// OneLetterInside reports whether two name keys (see NormalizeName) differ only by a
// letter added, dropped or changed inside one word of minLetterInsideLetters or more:
// NEGEL for Niegel, COLCIU for Calciu. Such names may also be different streets (Brizei,
// Brazei), so the lookup that uses it takes only a street the address itself is found on.
func OneLetterInside(registerKey, osmKey string) bool {
	registerWords, osmWords := strings.Fields(registerKey), strings.Fields(osmKey)
	if len(registerWords) != len(osmWords) {
		return false
	}
	differingWord := -1
	for i := range registerWords {
		if registerWords[i] != osmWords[i] {
			if differingWord >= 0 {
				return false
			}
			differingWord = i
		}
	}
	if differingWord < 0 {
		return false
	}
	shorterWord, longerWord := registerWords[differingWord], osmWords[differingWord]
	if len(shorterWord) > len(longerWord) {
		shorterWord, longerWord = longerWord, shorterWord
	}
	if len(longerWord)-len(shorterWord) > 1 || len(longerWord) < minLetterInsideLetters || !isLetters(longerWord) {
		return false
	}
	i := 0
	for i < len(shorterWord) && shorterWord[i] == longerWord[i] {
		i++
	}
	if len(longerWord) == len(shorterWord) { // a letter changed
		return shorterWord[i+1:] == longerWord[i+1:]
	}
	return shorterWord[i:] == longerWord[i+1:]
}

// genitiveEndings turn a word's genitive ending back into the nominative, as streets are
// named with either form: plural "-ilor" (CĂLĂRAȘI for Calea Călărașilor), the plural
// with its article too ("-ile", "-ele", "-ii": NAŢIUNILOR UNITE for Bulevardul Națiunile
// Unite, CUTEZĂTORILOR for Strada Cutezătorii),
// feminine "-ei" (RAHOVA for Strada Rahovei, VICTORIA for Calea Victoriei) and "-ii" (of
// nouns in "-ră", "-că", "-lă": CENTURII for Centura), and masculine "-ului" (MUREȘ for
// Strada Mureșului; the key has already lost the article of Mureșul, see withoutArticle),
// which after a vowel and "u" adds "-lui" only (BUZĂU for Strada Buzăului).
var genitiveEndings = []struct {
	genitive    string
	nominatives []string
}{
	{"ilor", []string{"i", "ile", "ii"}}, {"elor", []string{"ele"}}, {"ului", []string{"", "u"}}, {"ei", []string{"a"}},
	{"ii", []string{"a"}},
}

// Nominative returns a name key (see NormalizeName) with one word's genitive ending turned
// back into the nominative (see genitiveEndings), once for each such word, as long as two
// letters are left of it: VII for Strada Viilor, but "Mei" stays.
func Nominative(nameKey string) []string {
	keyWords := strings.Fields(nameKey)
	var forms []string
	for i, keyWord := range keyWords {
		for _, genitiveEnding := range genitiveEndings {
			stem, ok := strings.CutSuffix(keyWord, genitiveEnding.genitive)
			if !ok || len(stem) < 2 {
				continue
			}
			for _, nominativeEnding := range genitiveEnding.nominatives {
				if nominativeEnding == "u" && !isVowel(stem[len(stem)-1]) {
					continue // "-lui" follows a vowel and "u" only
				}
				forms = append(forms, withWord(keyWords, i, stem+nominativeEnding))
			}
			break
		}
	}
	return forms
}

// connectives are the small words inside street names that registers and OSM keep or
// leave out: "din" (Revoluției din 1989), "lui" (Calea lui Traian), "de", "la", "și".
var connectives = map[string]bool{"din": true, "lui": true, "de": true, "la": true, "si": true}

// WithoutConnectives returns a name key (see NormalizeName) without its connective words
// (see connectives): REVOLUŢIEI 1989 for Strada Revoluției din 1989. None when the key has
// no connective, or nothing else.
func WithoutConnectives(nameKey string) []string {
	keyWords := strings.Fields(nameKey)
	contentWords := slices.DeleteFunc(slices.Clone(keyWords), func(keyWord string) bool { return connectives[keyWord] })
	if len(contentWords) == len(keyWords) || len(contentWords) == 0 {
		return nil
	}
	return []string{strings.Join(contentWords, " ")}
}

// withWord returns keyWords joined into a name key, with the word at i replaced by newWord.
func withWord(keyWords []string, i int, newWord string) string {
	changedWords := slices.Clone(keyWords)
	changedWords[i] = newWord
	return strings.Join(changedWords, " ")
}

// InitialsMatch reports whether two names, as name key words, are alike: the same
// surname, and the words before it pair up in order, each pair equal or an initial and
// its name ("i" / "ioan", "gh" / "gheorghe"). Extra one-letter initials on either side
// are allowed (C. C. ARION / Constantin Arion), extra names are not (AL. CUZA is not
// Alexandru Ioan Cuza). Numbers and Roman numerals are never names ("1 Mai" is not "13
// Mai", "a IV-a" is not "a I-a").
func InitialsMatch(registerWords, osmWords []string) bool {
	registerSurnameAt, osmSurnameAt := len(registerWords)-1, len(osmWords)-1
	if registerSurnameAt < 1 && osmSurnameAt < 1 || registerWords[registerSurnameAt] != osmWords[osmSurnameAt] || slices.Equal(registerWords, osmWords) {
		return false
	}
	return firstNamesPair(registerWords[:registerSurnameAt], osmWords[:osmSurnameAt])
}

// firstNamesPair reports whether the first names of two names pair up as InitialsMatch
// allows, in any order (IVANOVICI D. MENDELEEV / Dimitri Ivanovici Mendeleev), trying both
// an initial's pairing and leaving it extra: in PETRE P. CARP / Petre Carp, the P. is extra
// rather than Petre's initial.
func firstNamesPair(registerWords, osmWords []string) bool {
	if len(registerWords) == 0 {
		return !slices.ContainsFunc(osmWords, func(osmWord string) bool { return len(osmWord) != 1 })
	}
	if len(registerWords[0]) == 1 && firstNamesPair(registerWords[1:], osmWords) {
		return true
	}
	for i, osmWord := range osmWords {
		if registerWords[0] == osmWord || isInitialOf(registerWords[0], osmWord) || isInitialOf(osmWord, registerWords[0]) {
			if firstNamesPair(registerWords[1:], slices.Delete(slices.Clone(osmWords), i, i+1)) {
				return true
			}
		}
	}
	return false
}

// isInitialOf reports whether initial abbreviates the name fullName ("gh" / "gheorghe").
func isInitialOf(initial, fullName string) bool {
	return len(initial) <= 2 && len(fullName) >= 3 && isLetters(fullName) && !romanNumeral.MatchString(fullName) && strings.HasPrefix(fullName, initial)
}

// SurnameMatch reports whether two names, given as name key words with whether a rank or
// profession came before them (see Street.Titled), are alike: one is the other without
// one or two of its first or middle names, the rest in the same order, and both end with
// the same surname of at least five letters (MIHAI is not Mihai Eminescu), or of any
// length after a rank or profession (PICTOR AMAN / Strada Pictor Theodor Aman). The
// register may leave out any (BALCESCU / Nicolae Bălcescu, JEAN STERIADI / Jean Alexandru
// Steriadi). OSM may leave out the register's first names (isFirstName: ION CREANGĂ /
// Strada Creangă), or any after a rank (G-RAL LEONARD MOCIULSCHI / Strada General
// Mociulschi), as long as the surname is not a first name itself: a short OSM name is
// often a saint's ("Sfântul Gheorghe"), which must not match "Lazăr Gheorghe" or "Ion
// Gheorghe". Numbers left out mark another street ("II Căpșunilor" is not "Căpșunilor").
func SurnameMatch(registerWords []string, registerTitled bool, osmWords []string, osmTitled bool) bool {
	if _, ok := namesLeftOut(registerWords, osmWords, registerTitled); ok {
		return true
	}
	registerLeftOut, ok := namesLeftOut(osmWords, registerWords, osmTitled)
	return ok && !isFirstName(registerWords[len(registerWords)-1]) &&
		(osmTitled || !slices.ContainsFunc(registerLeftOut, func(leftOutWord string) bool { return !isFirstName(leftOutWord) }))
}

// namesLeftOut returns the one or two words of longerWords that shorterWords leaves out,
// when shorterWords is longerWords without them, the rest in the same order, ending with
// the same surname, and the words left out are no numbers. A short name of one word must
// be a surname of at least five letters to tell a street, unless a rank or profession
// (titled) shows it is a surname; of more words, any (BERNARD SHAW / George Bernard
// Shaw).
func namesLeftOut(shorterWords, longerWords []string, titled bool) (leftOut []string, ok bool) {
	extraCount := len(longerWords) - len(shorterWords)
	surname := shorterWords[len(shorterWords)-1]
	tooShort := len(shorterWords) < 2 && len(surname) < 5 && !(titled && !isFirstName(surname))
	if extraCount < 1 || extraCount > 2 || tooShort || longerWords[len(longerWords)-1] != surname {
		return nil, false
	}
	nextShorterWord := 0 // the word of shorterWords to find next among longerWords
	for _, longerWord := range longerWords[:len(longerWords)-1] {
		switch {
		case nextShorterWord < len(shorterWords)-1 && longerWord == shorterWords[nextShorterWord]:
			nextShorterWord++
		case !isLetters(longerWord) || romanNumeral.MatchString(longerWord):
			return nil, false
		default:
			leftOut = append(leftOut, longerWord)
		}
	}
	return leftOut, nextShorterWord == len(shorterWords)-1
}

// SurnameFirstNameMatch reports whether an OSM name written surname first, as Hungarian
// names are, is the register's surname followed by first names it leaves out (KOVARI /
// Strada Kővári László). The words left out must be first names (isFirstName: IZVOR is not
// Izvorul Giumalăului), and the register's surname not one (MIHAI is not Mihai Viteazu).
func SurnameFirstNameMatch(registerWords []string, registerTitled bool, osmWords []string) bool {
	if len(osmWords) < 2 || isFirstName(registerWords[len(registerWords)-1]) {
		return false
	}
	leftOut, ok := namesLeftOut(registerWords, surnameLast(osmWords), registerTitled)
	return ok && !slices.ContainsFunc(leftOut, func(leftOutWord string) bool { return !isFirstName(leftOutWord) })
}

// SurnameFirstMatch reports whether two names of at least two words are alike as
// InitialsMatch allows once the one written surname first is put back in order (its first
// word moved to the end): "alexandr xenopol" / "xenopol d alexandr".
func SurnameFirstMatch(registerWords, osmWords []string) bool {
	if len(registerWords) < 2 || len(osmWords) < 2 {
		return false
	}
	return InitialsMatch(surnameLast(registerWords), osmWords) || InitialsMatch(registerWords, surnameLast(osmWords))
}

// SameWords reports whether two names of at least two words have the same words, in
// another order.
func SameWords(registerWords, osmWords []string) bool {
	if len(registerWords) < 2 || len(registerWords) != len(osmWords) || slices.Equal(registerWords, osmWords) {
		return false
	}
	return slices.Equal(slices.Sorted(slices.Values(registerWords)), slices.Sorted(slices.Values(osmWords)))
}

// surnameLast puts a name written surname first back in order.
func surnameLast(nameWords []string) []string {
	return append(slices.Clone(nameWords[1:]), nameWords[0])
}

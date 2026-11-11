package address

// nameVariants are spellings and abbreviations the register and OSM use for one first
// name, or one word of a name: ION SLAVICI is Strada Ioan Slavici, GHE. or GEORGE is
// Gheorghe. Name keys use the form each maps to (see nameTokens). Collected from the
// register streets left unresolved that differ from an OSM street of the same town in that
// word alone, in several towns.
var nameVariants = map[string]string{
	"ioan":   "ion",
	"george": "gheorghe", "gheorge": "gheorghe", "ghe": "gheorghe", "georg": "gheorghe",
	"alex":    "alexandru",
	"niculae": "nicolae", "nicoale": "nicolae", "nic": "nicolae",
	"contantin": "constantin", // a common misspelling, in the register and OSM alike
	"dimitrie":  "dumitru", "dimitru": "dumitru", "dimitrescu": "dumitrescu", "niculescu": "nicolescu",
	"duilu":   "duiliu",
	"horea":   "horia",
	"theodor": "teodor", "th": "teodor",
	"take":   "tache",
	"samuil": "samuel", "samuiel": "samuel",
	"octav":    "octavian",
	"ovid":     "ovidiu",
	"grigorie": "grigore",
	"iacov":    "iacob",
	"iosef":    "iosif", "jozsef": "iosif", "jozef": "iosif", "josef": "iosif",
	"ioseph":    "joseph", // Joseph keeps its J for initials (J. R. KIPLING)
	"mihail":    "mihai",
	"elisaveta": "elisabeta", "elizabeta": "elisabeta",
	"caterina": "ecaterina",
	"emanuel":  "emanoil", "emmanuel": "emanoil",
	// Hungarian first names: the Hungarian form of Cătălina (VARGA KATALIN / Strada Cătălina
	// Varga), and the old spelling of Ferenc (LISZT FERENCZ / Strada Liszt Ferenc). Other
	// Hungarian names have Romanian forms that are also surnames or common first names
	// (Tamás / Tamaș, János / Ion), so they are left as they are.
	"katalin": "catalina", "ferencz": "ferenc",
	// German names of Banat and Transylvania, written the Romanian way or not.
	"frantz": "franz", "iohann": "johann", "nicolaus": "nikolaus", "valter": "walter", "henry": "henri",
	// Abbreviated words of names: TG. JIULUI, LOG. TĂUTU.
	"tg": "targu", "log": "logofat", "rev": "revolutiei", "gh": "gheorghe", "gr": "grigore",
	// Abbreviated months, so that a date's year is dropped after them too (REVOLUŢIEI DIN 22
	// DEC.1989); not "ian" and "mar", which are also a name and a word (IAN HUSS).
	"feb": "februarie", "apr": "aprilie", "iun": "iunie", "iul": "iulie", "aug": "august",
	"sep": "septembrie", "sept": "septembrie", "oct": "octombrie", "nov": "noiembrie", "noembrie": "noiembrie", "dec": "decembrie",
	// The short form of a genitive: MEMORANDUMULUI is Strada Memorandului.
	"memorandumului": "memorandului",
	// Gârbău's genitive written with "o", and with the old "î" (VALEA GÎRBOULUI, Valea
	// Gârboului in Florești, Cluj, is Strada Valea Gârbăului).
	"garboului": "garbaului", "girboului": "garbaului",
}

// firstNames are first names common in street names. The register writes them where OSM
// sometimes leaves them out (ION CREANGĂ / Strada Creangă); see isFirstName.
var firstNames = []string{
	"alexandru", "andrei", "anton", "august", "aurel", "avram", "constantin", "costache",
	"dan", "daniel", "david", "dumitru", "emil", "eugen", "gavril", "gheorghe", "grigore",
	"iacob", "ilie", "ion", "iosif", "iuliu", "mihai", "mircea", "nicolae", "octavian",
	"ovidiu", "panait", "paul", "pavel", "petre", "petru", "radu", "samuel", "simion",
	"stefan", "teodor", "toma", "traian", "tudor", "vasile", "victor",
	"ana", "ecaterina", "elena", "elisabeta", "maria",
	// Hungarian first names, which OSM writes after the surname (Strada Kővári László).
	"adam", "andras", "antal", "arpad", "attila", "bela", "denes", "endre", "ferenc",
	"gabor", "gaspar", "geza", "gyorgy", "gyula", "ignac", "imre", "istvan", "janos",
	"jozsef", "karoly", "lajos", "laszlo", "lorinc", "mihaly", "miklos", "pal", "peter",
	"sandor", "tamas", "zoltan", "zsigmond",
}

// firstNameKeys holds firstNames as name keys write them (see nameTokens): "alexandr".
var firstNameKeys = func() map[string]bool {
	nameWordKeys := make(map[string]bool, len(firstNames))
	for _, firstName := range firstNames {
		nameWordKeys[nameWordKey(firstName)] = true
	}
	return nameWordKeys
}()

// isFirstName reports whether a word of a name key is a common first name.
func isFirstName(keyWord string) bool { return firstNameKeys[keyWord] }

// nameWordKey is the key form of one word of a name: its variant's form, without the
// article.
func nameWordKey(word string) string { return withoutArticle(nameVariant(word)) }

// nameVariant returns the form name keys use for a word (see nameVariants).
func nameVariant(word string) string {
	if variantForm, ok := nameVariants[word]; ok {
		return variantForm
	}
	return word
}

package address

import (
	"slices"
	"testing"
)

func TestClean(t *testing.T) {
	tests := map[string]string{
		"Str. GEN. Ştefan-cel-Mare": "str gen stefan cel mare",
		"Bucureşti":                 "bucuresti", // cedilla
		"București":                 "bucuresti", // comma below
		"  Bistriţa-Năsăud ":        "bistrita nasaud",
		"MARCU'S":                   "marcu s",
	}
	for text, want := range tests {
		if got := Clean(text); got != want {
			t.Errorf("Clean(%q) = %q, want %q", text, got, want)
		}
	}
	// The definite article: OSM names the sectors "Sector 2", the register "Sectorul 2".
	for _, samePlace := range [][2]string{{"Sectorul 2", "Sector 2"}, {"Viteazul", "Viteazu"}, {"Viteazu", "Viteaz"}} {
		if NormalizeName(samePlace[0]) != NormalizeName(samePlace[1]) {
			t.Errorf("%q and %q should normalize alike", samePlace[0], samePlace[1])
		}
	}
	for _, differentPlaces := range [][2]string{{"Plaiu", "Plai"}, {"Teiu", "Tei"}, {"Anul 1864", "Anul 1821"}} {
		if NormalizeName(differentPlaces[0]) == NormalizeName(differentPlaces[1]) {
			t.Errorf("%q and %q are different places", differentPlaces[0], differentPlaces[1])
		}
	}
}

func TestFold(t *testing.T) {
	for _, spellingPair := range [][2]string{
		{"CÎMPULUI", "Câmpului"},                                        // î before the 1993 reform
		{"Roşiori de Vede", "Roșiorii de Vede"},                         // a doubled letter
		{"ALEKSANDR SERGHEEVICI PUŞKIN", "Alexandr Sergheevici Pușkin"}, // ks for x
		{"STEFAN STOICA", "Ștefan Stoika"},                              // k for c
		{"ELENA TEODORINI", "Elena Theodorini"},                         // th for t
		{"GHEORGHE COSTA-FORU", "Gheorghe Costaforu"},                   // words joined
		{"C.F.R.", "CFR"},                                               // initials with dots
	} {
		if firstFolded, secondFolded := Fold(spellingPair[0]), Fold(spellingPair[1]); firstFolded != secondFolded {
			t.Errorf("Fold(%q) = %q, Fold(%q) = %q: want the same", spellingPair[0], firstFolded, spellingPair[1], secondFolded)
		}
	}
	for _, spellingPair := range [][2]string{
		{"a IV-a", "a V-a"},    // Roman numerals keep their place
		{"1 Mai", "13 Mai"},    // numbers too
		{"F FERME", "Ferme E"}, // letters doubled across words
		{"Câmpeni", "Câmpina"}, // e is not i
	} {
		if firstFolded, secondFolded := Fold(spellingPair[0]), Fold(spellingPair[1]); firstFolded == secondFolded {
			t.Errorf("Fold(%q) = Fold(%q) = %q: want them apart", spellingPair[0], spellingPair[1], firstFolded)
		}
	}
	for rawName, want := range map[string]string{
		"Gheorghe Costa-Foru":  "gheorghecostaforu",
		"Strada a IV-a":        "stradaa iv a",
		"Bd. 1 Decembrie 1918": "bd 1 decembrae 1918",
	} {
		if got := Fold(rawName); got != want {
			t.Errorf("Fold(%q) = %q, want %q", rawName, got, want)
		}
	}
}

func TestParseStreet(t *testing.T) {
	tests := []struct {
		rawStreet  string
		kind       StreetKind
		streetType string
		nameKey    string
		villageKey string
	}{
		{"Str. CEAHLAU", NamedStreet, "strada", "ceahlau", ""},
		{"Str. COMUNA DIN PARIS", NamedStreet, "strada", "comuna din paris", ""},
		{"Splai Bahlui Mal Drept", NamedStreet, "splai", "bahlui", ""},
		{"Strada Ceahlău", NamedStreet, "strada", "ceahlau", ""},
		{"B-dul DIMITRIE POMPEI", NamedStreet, "bulevard", "dumitr pompei", ""},
		{"Bulevardul Dimitrie Pompei", NamedStreet, "bulevard", "dumitr pompei", ""},
		{"Sos. COLENTINA", NamedStreet, "sosea", "colentina", ""},
		{"Șoseaua Colentina", NamedStreet, "sosea", "colentina", ""},
		{"P-ta UNIRII", NamedStreet, "piata", "unirii", ""},
		{"Str. G-RAL ATANASIE DEMOSTHEN", NamedStreet, "strada", "atanasie demosthen", ""},
		{"Strada General Atanasie Demosthen", NamedStreet, "strada", "atanasie demosthen", ""},
		{"Str. CAP. IVAN ANGHELACHE", NamedStreet, "strada", "ivan anghelache", ""},
		{"Str. Cpt. Av. Alexandru Şerbănescu", NamedStreet, "strada", "alexandr serbanesc", ""},
		{"Str. AL. I. CUZA", NamedStreet, "strada", "al i cuza", ""}, // Al. = Alexandru, not Aleea
		{"Aleea Teilor", NamedStreet, "alee", "teilor", ""},
		{"MIHAI VITEAZU", NamedStreet, "", "mihai viteaz", ""},
		{"Strada Mihai Viteazul", NamedStreet, "strada", "mihai viteaz", ""},
		{"B-dul 1 Decembrie 1918", NamedStreet, "bulevard", "1 decembrie", ""},
		{"Str. Anul 1864", NamedStreet, "strada", "anul 1864", ""},        // a year that is not a date stays
		{"Bulevardul Drumul Taberei", NamedStreet, "drum", "taberei", ""}, // the second type wins
		{"Str. C-tin Brâncoveanu", NamedStreet, "strada", "constantin brancovean", ""},
		{"Str. Erou", NamedStreet, "strada", "erou", ""}, // only a title: keep it
		{"Str. Calea Bucureşti", NamedStreet, "calea", "bucuresti", ""},
		{"Zona Industrială Vest", NamedArea, "", "vest", ""},
		{"PARC INDUSTRIAL TETAROM I", NamedArea, "", "tetarom i", ""},
		{"Str. Cartierul Latin", NamedArea, "", "latin", ""},
		{"Com. NUSFALAU", NoStreet, "", "", ""},
		{"Sat LUNCA", NoStreet, "", "", "lunca"},
		{"", NoStreet, "", "", ""},
		{"DN 28", NamedStreet, "", "dn28", ""},
		{"DN1", NamedStreet, "", "dn1", ""},
		{"DJ 709 B, KM 3", NamedStreet, "", "dj709b", ""},
		{"Drumul Național 1", NamedStreet, "", "dn1", ""},
		{"Km 5", NoStreet, "", "", ""},
	}
	for _, tt := range tests {
		got := ParseStreet(tt.rawStreet)
		if got.Kind != tt.kind || got.Type != tt.streetType || got.NameKey != tt.nameKey || got.villageKey != tt.villageKey {
			t.Errorf("ParseStreet(%q) = {kind %d, type %q, name %q, village %q}, want {kind %d, type %q, name %q, village %q}",
				tt.rawStreet, got.Kind, got.Type, got.NameKey, got.villageKey, tt.kind, tt.streetType, tt.nameKey, tt.villageKey)
		}
	}
}

func TestParseNumber(t *testing.T) {
	tests := map[string]Number{
		"12":       {Key: "12", Value: 12},
		"12A":      {Key: "12a", Value: 12},
		"12 A":     {Key: "12a", Value: 12},
		"12/A":     {Key: "12a", Value: 12},
		"12-14":    {Key: "12-14", Value: 12},
		"12 - 14":  {Key: "12-14", Value: 12},
		"12A-14":   {Key: "12a-14", Value: 12},
		"12/1":     {Key: "12/1", Value: 12},
		"12bis":    {Key: "12bis", Value: 12},
		"nr. 7":    {Key: "7", Value: 7},
		"66 şi 68": {Key: "66", Value: 66},
		"12, A9":   {Key: "12", Value: 12},
		"FN":       {},
		"F.N.":     {},
		"-":        {},
		"0":        {},
		"KM 5":     {},
		"123456":   {}, // a postal code, not a house number
	}
	for rawNumber, want := range tests {
		if got := ParseNumber(rawNumber); got != want {
			t.Errorf("ParseNumber(%q) = %+v, want %+v", rawNumber, got, want)
		}
	}
}

func TestParseLocality(t *testing.T) {
	tests := []struct {
		rawCounty, rawLocality string
		sector                 int
		want                   Locality
	}{
		{"Cluj", "Sat Floreşti, Comuna Floreşti", 0, Locality{CountyKey: "cluj", UATKey: "floresti", UATKind: Comuna, settlementKey: "floresti"}},
		{"Bihor", "Loc. Băiţa, Oraş Nucet", 0, Locality{CountyKey: "bihor", UATKey: "nucet", UATKind: Oras, settlementKey: "baita"}},
		{"Cluj", "Municipiul Cluj-Napoca", 0, Locality{CountyKey: "cluj", UATKey: "cluj napoca", UATKind: Municipiu}},
		{"Ilfov", "Comuna Berceni", 0, Locality{CountyKey: "ilfov", UATKey: "berceni", UATKind: Comuna}},
		{"Dolj", "Craiova", 0, Locality{CountyKey: "dolj", settlementKey: "craiova"}},
		{"Bucureşti", "Bucureşti Sectorul 2", 0, Locality{CountyKey: "bucuresti", UATKey: "bucuresti", UATKind: Municipiu, settlementKey: "sector 2", Sector: 2}},
		{"Bucureşti", "Bucureşti", 4, Locality{CountyKey: "bucuresti", UATKey: "bucuresti", UATKind: Municipiu, settlementKey: "sector 4", Sector: 4}},
		// The locality wins over the sector field when they disagree.
		{"Bucureşti", "Bucureşti Sectorul 2", 5, Locality{CountyKey: "bucuresti", UATKey: "bucuresti", UATKind: Municipiu, settlementKey: "sector 2", Sector: 2}},
		{"Bucureşti", "Bucureşti", 0, Locality{CountyKey: "bucuresti", UATKey: "bucuresti", UATKind: Municipiu}},
		{"Vâlcea", "***localitatea negasita***", 0, Locality{CountyKey: "valcea"}},
	}
	for _, tt := range tests {
		if got := ParseLocality(tt.rawCounty, tt.rawLocality, tt.sector); got != tt.want {
			t.Errorf("ParseLocality(%q, %q) = %+v, want %+v", tt.rawCounty, tt.rawLocality, got, tt.want)
		}
	}
}

func TestParse(t *testing.T) {
	address := Parse("Cluj", "Municipiul Cluj-Napoca", "Str. Florilor nr. 12A", "", "Bl. M 25", 0)
	if address.Street.NameKey != "florilor" || address.Number.Key != "12a" || address.BlockKey != "m25" {
		t.Errorf("number in street field: got street %q number %q block %q", address.Street.NameKey, address.Number.Key, address.BlockKey)
	}
	// Without "nr" the trailing number is part of the name.
	address = Parse("Alba", "Municipiul Alba Iulia", "B-dul 1 Decembrie 1918", "", "", 0)
	if address.Street.NameKey != "1 decembrie" || address.Number.Key != "" {
		t.Errorf("trailing year: got street %q number %q", address.Street.NameKey, address.Number.Key)
	}
}

func TestBlocks(t *testing.T) {
	for rawBlock, want := range map[string]string{"M 25": "m25", "84": "84", "7 C": "7c", "Bl. 14 Sc. B": "14", "0": "", "": ""} {
		if got := ParseBlock(rawBlock); got != want {
			t.Errorf("ParseBlock(%q) = %q, want %q", rawBlock, got, want)
		}
	}
	buildingNames := []string{"Bloc A2", "Bl. 14 Sc. B", "Blocul 8C", "Hotel Cerbul", "Bloc"}
	var got []string
	for _, buildingName := range buildingNames {
		got = append(got, BlockName(buildingName))
	}
	if want := []string{"a2", "14", "8c", "", ""}; !slices.Equal(got, want) {
		t.Errorf("BlockName(%v) = %v, want %v", buildingNames, got, want)
	}
}

func TestParsePostcode(t *testing.T) {
	for rawPostcode, want := range map[string]string{
		"400123": "400123", " 010101 ": "010101", // six digits, as since 2003
		"70000": "", "3400": "", "0": "", "": "", "4001a3": "", // the old codes and noise
	} {
		if got := ParsePostcode(rawPostcode); got != want {
			t.Errorf("ParsePostcode(%q) = %q, want %q", rawPostcode, got, want)
		}
	}
}

func TestDropLastLetter(t *testing.T) {
	got := DropLastLetter("dimitrie pompeiu")
	want := []string{"dimitri pompeiu", "dimitrie pompei"}
	if !slices.Equal(got, want) {
		t.Errorf("DropLastLetter = %q, want %q", got, want)
	}
	// Short words and road numbers keep their last character.
	if got := DropLastLetter("vasa dj606d"); len(got) != 0 {
		t.Errorf("DropLastLetter(short words, road number) = %q, want none", got)
	}
}

func TestNominative(t *testing.T) {
	for nameKey, want := range map[string][]string{
		"calea calarasilor":      {"calea calarasi", "calea calarasile", "calea calarasii"}, // plural
		"natiunilor unite":       {"natiuni unite", "natiunile unite", "natiunii unite"},
		"pavilioanelor":          {"pavilioanele"},
		"rahovei":                {"rahova"},         // feminine singular
		"revolutiei 1989":        {"revolutia 1989"}, // likewise, after an "i"
		"muresului":              {"mures"},          // masculine singular
		"buzaului":               {"buza", "buzau"},  // likewise, "-lui" after a vowel and "u"
		"centurii":               {"centura"},        // feminine singular in "-ii"
		"lacul florilor teiului": {"lacul flori teiului", "lacul florile teiului", "lacul florii teiului", "lacul florilor tei", "lacul florilor teiu"},
		"viilor":                 {"vii", "viile", "viii"},
		"ilor mei":               nil, // stems under two letters are kept
	} {
		if got := Nominative(nameKey); !slices.Equal(got, want) {
			t.Errorf("Nominative(%q) = %q, want %q", nameKey, got, want)
		}
	}
}

func TestWithoutConnectives(t *testing.T) {
	for nameKey, want := range map[string][]string{
		"revolutiei din 1989":    {"revolutiei 1989"},
		"horea closca si crisan": {"horea closca crisan"},
		"ion de la brad":         {"ion brad"},
		"revolutiei 1989":        nil, // nothing to leave out
		"din":                    nil, // nothing else
	} {
		if got := WithoutConnectives(nameKey); !slices.Equal(got, want) {
			t.Errorf("WithoutConnectives(%q) = %q, want %q", nameKey, got, want)
		}
	}
}

func TestOneLetterInside(t *testing.T) {
	for _, tt := range []struct {
		registerKey, osmKey string
		want                bool
	}{
		{"buzoeni", "buzoieni", true},             // a letter dropped inside
		{"jean steriadi", "jean sterriadi", true}, // added, in one of several words
		{"buzoeni", "buzaeni", true},              // changed (the lookup needs the house on the street)
		{"buzoeni", "buzaini", false},             // two changed
		{"hora", "horea", false},                  // too short a word
		{"buzoeni sud", "buzoieni nord", false},   // another word differs too
		{"buzoeni", "buzoeni", false},             // the same name
		{"dj6066", "dj60666", false},              // a road number
	} {
		if got := OneLetterInside(tt.registerKey, tt.osmKey); got != tt.want {
			t.Errorf("OneLetterInside(%q, %q) = %v, want %v", tt.registerKey, tt.osmKey, got, tt.want)
		}
	}
}

func TestNameForms(t *testing.T) {
	for _, registerAndOSM := range [][2]string{
		{"ION SLAVICI", "Strada Ioan Slavici"},
		{"GHE. DOJA", "Strada George Doja"},
		{"Str. SG.MAJ. VASILE TOPLICEANU", "Strada Vasile Topliceanu"},
		{"PLUT. MAJ. ION NEDELCU", "Strada Ion Nedelcu"},
		{"SFINT. VINERI", "Strada Sfânta Vineri"},
		{"TG. JIULUI", "Strada Târgu Jiului"},
		{"TH. PALLADY", "Bulevardul Theodor Pallady"},
		{"Şos. DE CENTURĂ", "Șoseaua de Centură"},                 // a ring road is a street like any other
		{"RÉT", "Rét utca"},                                       // a Hungarian name, its type at the end
		{"ALEXANDRU MORUZZI", "Strada Alexandru Moruzzi Voievod"}, // a title after the name
		{"JOZEF BEM", "Strada József Bem"},
		{"DUILIU ZAMFIRESCU", "Strada Duilu Zamfirescu"},
		{"GH.GR.CANTACUZINO", "Strada Gheorghe Grigore Cantacuzino"},
		{"REVOLUŢIEI DIN 22 DEC.1989", "Bulevardul Revoluției din 22 Decembrie 1989"}, // an abbreviated month
		{"SILVESTRU STRĂPUNGERE", "Străpungerea Silvestru"},                           // the type written last
		{"MR.SEVER NICULESCU", "Strada Maior Sever Nicolescu"},
		{"MARTIR ELENA NICOARĂ", "Strada Elena Nicoară"}, // Martir is a title
		{"SFÎNTU GHEORGHE", "Strada Sfântul Gheorghe"},
		{"IAN HUSS", "Strada Ian Huss"},
		{"CONSTANTIN NOICA", "Strada Contantin Noica"},
		{"Rev. 16-22 dec.89", "Bulevardul Revoluției 16-22 Decembrie"},
		{"SAMUIEL BRASSAI", "Strada Samuel Brassai"},
		{"VARGA KATALIN", "Strada Varga Cătălina"},
		{"LISZT FERENCZ", "Strada Liszt Ferenc"},
		{"15 NOIEMBRIE", "Strada 15 Noembrie"},
		{"JOSEPH GABRIEL", "Strada Ioseph Gabriel"},
		{"NISIPOASA", "Drumul Nisipoasa"},
		{"DRM. NISIPOASA", "Drumul Nisipoasa"},
		{"B-dul DRUMUL TABEREI", "Drumul Taberei"},
		{"Str. D-NA STANCA", "Strada Doamna Stanca"},
		{"Lt. col. D-tru Milea", "Strada Locotenent Colonel Dumitru Milea"},
		{"S-dela CANTA", "Stradela Canta"},
		{"F-DT PLEVNEI", "Fundătura Plevnei"},
		{"DAVID EMANUEL", "Strada David Emmanuel"},
		{"VALEA GIRBOULUI", "Strada Valea Gârbăului"},
		{"Valea Gârboului", "Strada Valea Gârbăului"},
	} {
		if registerKey, osmKey := ParseStreet(registerAndOSM[0]).NameKey, ParseStreet(registerAndOSM[1]).NameKey; registerKey != osmKey {
			t.Errorf("%q -> %q, %q -> %q: want the same name", registerAndOSM[0], registerKey, registerAndOSM[1], osmKey)
		}
	}
	for rawStreet, want := range map[string]string{
		"Ale. Teilor": "alee", "Int. Florilor": "intrare", "Cal. Victoriei": "calea",
		"Fund. Morii": "fundatura", "Str-la Fagului": "stradela",
	} {
		if got := ParseStreet(rawStreet).Type; got != want {
			t.Errorf("ParseStreet(%q).Type = %q, want %q", rawStreet, got, want)
		}
	}
	if !ParseStreet("Strada General Mociulschi").Titled || ParseStreet("Strada Sfântul Gheorghe").Titled {
		t.Error("a rank is a title, a saint is not")
	}
	if !isFirstName("alexandr") || !isFirstName("ion") || isFirstName("lazar") {
		t.Error("isFirstName takes name key words")
	}
}

func TestEForI(t *testing.T) {
	if got := EForI("ioan nechita"); !slices.Equal(got, []string{"ioan nichita"}) {
		t.Errorf("EForI = %q", got)
	}
	if got := EForI("pietei"); !slices.Equal(got, []string{"pietii"}) {
		t.Errorf("the genitive ending -ei is -ii: %q", got)
	}
	if got := EForI("petre lemne"); got != nil {
		t.Errorf("short words keep their e: %q", got)
	}
	// Rachetei and Răchitei differ in another letter too: one side's form is not the other.
	if got := EForI("rachetei"); slices.Contains(got, "rachitei") {
		t.Errorf("EForI(rachetei) = %q", got)
	}
}

func TestWithoutGlideI(t *testing.T) {
	for nameKey, want := range map[string]string{"cimitir evreiesc": "cimitir evreesc", "buzoieni": "buzoeni", "ploiesti": "ploesti"} {
		if got := WithoutGlideI(nameKey); !slices.Equal(got, []string{want}) {
			t.Errorf("WithoutGlideI(%q) = %q, want %q", nameKey, got, want)
		}
	}
	for _, nameKey := range []string{"mihai viteaz", "pietei", "viilor"} {
		if got := WithoutGlideI(nameKey); got != nil {
			t.Errorf("WithoutGlideI(%q) = %q, want none", nameKey, got)
		}
	}
}

func TestUnnoted(t *testing.T) {
	for rawStreet, want := range map[string]string{
		"PELBARTUS (DE TIMISOARA)":              "pelbartus",
		"Strada Martir Cornel Popescu (1918)":   "cornel popesc",
		"MARTIRILOR 1989 (CABINET MEDICAL NR.1": "martirilor 1989",
		"MARIN TEODORESCU (ZAVAIDOC)":           "marin teodoresc",
		"Strada Pelbartus":                      "",
	} {
		if got := ParseStreet(rawStreet).UnnotedKey; got != want {
			t.Errorf("ParseStreet(%q).UnnotedKey = %q, want %q", rawStreet, got, want)
		}
	}
	if got := ParseStreet("MARIN TEODORESCU (ZAVAIDOC)").NameKey; got != "marin teodoresc zavaidoc" {
		t.Errorf("the note stays in the name: %q", got)
	}
}

func TestOrdinalName(t *testing.T) {
	for rawStreet, want := range map[string]string{
		"a II-a": "2", "Str. A 2-A": "2", "a-II-a": "2", "a II- a": "2", "Str. a V - a": "5",
		"AI-A": "1", "Str. I-a": "1", "I": "1", "Strada II": "2", "Strada 02": "2",
		"Strada Prima": "1", "Strada a Doua": "2", "Bulevardul al II-lea": "2", "Strada a XIV-a": "14",
		// Not ordinals alone: names that keep their words.
		"Strada Nouă": "noua", "Strada Carol I": "carol i", "Strada 1 Mai": "1 mai", "Strada Via": "via",
		"VII": "vii", "Strada a VII-a": "7",
	} {
		if got := ParseStreet(rawStreet).NameKey; got != want {
			t.Errorf("ParseStreet(%q).NameKey = %q, want %q", rawStreet, got, want)
		}
	}
	if got := ParseStreet("Strada I (faleza)").UnnotedKey; got != "1" {
		t.Errorf("a numbered street with a note: Unnoted = %q, want 1", got)
	}
}

func TestHouseNumberBlock(t *testing.T) {
	for houseNumber, want := range map[string]string{
		"Bl. F2": "f2", "F2": "f2", "A140": "a140", "D16": "d16", "CZ 3": "cz3",
		"12": "", "12A": "", "FN": "", "KM12": "", "NR 5": "",
	} {
		if got := HouseNumberBlock(houseNumber); got != want {
			t.Errorf("HouseNumberBlock(%q) = %q, want %q", houseNumber, got, want)
		}
	}
}

func TestSurnameFirstNameMatch(t *testing.T) {
	for _, tt := range []struct {
		register, osm string
		want          bool
	}{
		{"KOVARI", "Strada Kővári László", true},
		{"CPT ANDREESCU", "Strada Căpitan Andreescu Ion", true},
		{"IZVOR", "Strada Izvorul Giumalăului", false}, // not a first name after it
		{"PRUNDU", "Strada Prundu Mic", false},
		{"MIHAI", "Strada Mihai Viteazu", false}, // a first name is no surname
	} {
		register, osm := ParseStreet(tt.register), ParseStreet(tt.osm)
		if got := SurnameFirstNameMatch(register.NameWords, register.Titled, osm.NameWords); got != tt.want {
			t.Errorf("SurnameFirstNameMatch(%q, %q) = %v, want %v", tt.register, tt.osm, got, tt.want)
		}
	}
}

func TestStreetParts(t *testing.T) {
	for _, tt := range []struct {
		rawStreet string
		nameKeys  []string // of the parts, "" for a part that is no named street
	}{
		{"Calea ARADULUI, DN 69 KM 6 + 625 STG", []string{"aradului", "dn69", ""}},
		{"Calea TORONTALULUI DN 6, KM.5, 7", []string{"torontalului", "dn6", "", "7"}},
		{"Vasile Alecsandri si Constantin Daniel", []string{"vasile alecsandri", "constantin daniel"}},
		{"Str. CRISAN - INCINTA S.C. SLATEX SA", []string{"crisan", ""}}, // "incinta" makes a named area
		{"Str. FLORILOR", nil},
	} {
		var nameKeys []string
		for _, part := range Parse("Cluj", "Municipiul Cluj-Napoca", tt.rawStreet, "", "", 0).StreetParts {
			nameKey := part.NameKey
			if part.Kind != NamedStreet {
				nameKey = ""
			}
			nameKeys = append(nameKeys, nameKey)
		}
		if !slices.Equal(nameKeys, tt.nameKeys) {
			t.Errorf("%q: parts %q, want %q", tt.rawStreet, nameKeys, tt.nameKeys)
		}
	}
}

func TestKilometres(t *testing.T) {
	for _, tt := range []struct {
		rawStreet, rawNumber string
		want                 float64
	}{
		{"DN 69 KM 6 + 625 STG", "", 6.625},
		{"DN 68, KM 3,2", "", 3.2},
		{"Şos. Brăilei Km.7", "", 7},
		{"DN 1", "KM 489", 489},
		{"DN 1", "12", 0}, // a house number wins
	} {
		if got := Parse("Cluj", "Comuna Floreşti", tt.rawStreet, tt.rawNumber, "", 0).Number.Kilometres; got != tt.want {
			t.Errorf("%q %q: %v km, want %v", tt.rawStreet, tt.rawNumber, got, tt.want)
		}
	}
}

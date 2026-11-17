package address

import "testing"

func TestParseANAFLocality(t *testing.T) {
	tests := []struct {
		name, county, locality string
		wantCounty, wantUAT    string
		wantKind               UATKind
		wantSettlement         string
		wantSector             int
	}{
		{"a village of a commune", "ARGEŞ", "Sat Budeasa Mare Com. Budeasa", "arges", "budeasa", Comuna, "budeasa mare", 0},
		{"a commune", "ARGEŞ", "Com. Poiana Lacului", "arges", "poiana lacului", Comuna, "", 0},
		{"a city", "BRAŞOV", "Mun. Braşov", "brasov", "brasov", Municipiu, "", 0},
		{"a town", "ILFOV", "Orş. Bragadiru", "ilfov", "bragadir", Oras, "", 0},
		{"a sector of Bucharest", "MUNICIPIUL BUCUREŞTI", "Sector 3 Mun. Bucureşti", "bucuresti", "bucuresti", Municipiu, "sector 3", 3},
		{"a locality of a city", "BISTRIŢA-NĂSĂUD", "Loc. Unirea Mun. Bistriţa", "bistrita nasaud", "bistrita", Municipiu, "unirea", 0},
		{"a village named with the word Sat", "GORJ", "Sat Cerna Sat Com. Padeş", "gorj", "pades", Comuna, "cerna sat", 0},
		{"a commune named by a date", "ALBA", "Com. 1 Decembrie", "alba", "1 decembrie", Comuna, "", 0},
		{"no designation: the register's single name", "CLUJ", "Floreşti", "cluj", "", UnknownKind, "floresti", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseANAF(tt.county, tt.locality, "", "", "")
			locality := got.Locality
			if locality.CountyKey != tt.wantCounty || locality.UATKey != tt.wantUAT || locality.UATKind != tt.wantKind ||
				got.SettlementKey() != tt.wantSettlement || locality.Sector != tt.wantSector {
				t.Errorf("got %+v, settlement %q", locality, got.SettlementKey())
			}
		})
	}
}

func TestParseANAFStreet(t *testing.T) {
	tests := []struct {
		street   string
		wantKind StreetKind
		wantType string
		wantName string
	}{
		{"Str. Gara Herăstrău", NamedStreet, "strada", "gara herastrau"},
		{"Prl. Ghencea", NamedStreet, "prelungire", "ghencea"},
		{"Car. Podgoria", NamedArea, "", "podgoria"},
		{"Sat   JUCU DE MIJLOC", NoStreet, "", ""},
	}
	for _, tt := range tests {
		got := ParseANAF("CLUJ", "Mun. Cluj-Napoca", tt.street, "6", "")
		if got.Street.Kind != tt.wantKind || got.Street.Type != tt.wantType || got.Street.NameKey != tt.wantName {
			t.Errorf("%q: kind %v, type %q, name %q; want %v, %q, %q", tt.street, got.Street.Kind, got.Street.Type, got.Street.NameKey, tt.wantKind, tt.wantType, tt.wantName)
		}
		if got.Number.Key != "6" {
			t.Errorf("%q: number %q", tt.street, got.Number.Key)
		}
	}
}

func TestDomicileBlock(t *testing.T) {
	for addressLine, wantBlockKey := range map[string]string{
		"JUD. SĂLAJ, MUN. ZALĂU, BLD. MIHAI VITEAZUL, NR.34, BL.16, AP.6":                       "16",
		"MUNICIPIUL BUCUREŞTI, SECTOR 3, ALE BARAJUL IEZERU, NR.2, BL.M1A+B, SC.B, ET.3, AP.35": "m1ab",
		"JUD. BUZĂU, MUN. BUZĂU, BLD. NICOLAE TITULESCU, NR.61":                                 "",
	} {
		if got := ParseBlock(DomicileBlock(addressLine)); got != wantBlockKey {
			t.Errorf("block of %q = %q, want %q", addressLine, got, wantBlockKey)
		}
	}
}

func TestSamePlace(t *testing.T) {
	tests := []struct {
		name   string
		first  [4]string // county, locality, street, number, as ANAF writes them
		second [4]string
		want   bool
	}{
		{"the same address",
			[4]string{"MUNICIPIUL BUCUREŞTI", "Sector 6 Mun. Bucureşti", "Şos. Virtuţii", "148"},
			[4]string{"MUNICIPIUL BUCUREŞTI", "Sector 6 Mun. Bucureşti", "Sos Virtutii", "148"}, true},
		{"another sector",
			[4]string{"MUNICIPIUL BUCUREŞTI", "Sector 6 Mun. Bucureşti", "Şos. Virtuţii", "148"},
			[4]string{"MUNICIPIUL BUCUREŞTI", "Sector 2 Mun. Bucureşti", "Str. Gara Herăstrău", "6"}, false},
		{"another street", [4]string{"CLUJ", "Mun. Cluj-Napoca", "Str. Avram Iancu", "10"}, [4]string{"CLUJ", "Mun. Cluj-Napoca", "Str. Horea", "10"}, false},
		{"another number", [4]string{"CLUJ", "Mun. Cluj-Napoca", "Str. Avram Iancu", "10"}, [4]string{"CLUJ", "Mun. Cluj-Napoca", "Str. Avram Iancu", "12"}, false},
		{"another UAT", [4]string{"ILFOV", "Com. Adunaţii-Copăceni", "", ""}, [4]string{"ILFOV", "Orş. Bragadiru", "Str. Speranţei", "40"}, false},
		{"another village", [4]string{"ALBA", "Sat Ţaga Com. Ţaga", "", "18"}, [4]string{"ALBA", "Sat Măhal Com. Ţaga", "", "18"}, false},
		{"the words in another order, one spelled before 1993",
			[4]string{"HUNEDOARA", "Mun. Hunedoara", "Str. MR. IOAN MIRCEA STÎNGĂ", "16"},
			[4]string{"HUNEDOARA", "Mun. Hunedoara", "Str. Stângă Ioan Mircea", "16"}, true},
		{"a genitive", [4]string{"TIMIŞ", "Sat Ghiroda Com. Ghiroda", "Cal. Lugoj", "3"}, [4]string{"TIMIŞ", "Sat Ghiroda Com. Ghiroda", "Calea LUGOJULUI", "3"}, true},
		{"an initial", [4]string{"PRAHOVA", "Orş. Breaza", "Str. M.EMINESCU", "1a"}, [4]string{"PRAHOVA", "Orş. Breaza", "Str. Mihail Eminescu", "1a"}, true},
		{"the village written as the street", [4]string{"BISTRIŢA-NĂSĂUD", "Sat Rusu Bârgăului Com. Josenii Bârgăului", "", "283"},
			[4]string{"BISTRIŢA-NĂSĂUD", "Sat Rusu Bârgăului Com. Josenii Bârgăului", "Rusu Bîrgăului", "283"}, true},
		{"the village left out", [4]string{"ILFOV", "Sat Măgurele Orş. Măgurele", "Str. REACTORULUI", "30"}, [4]string{"ILFOV", "Orş. Măgurele", "Str. Reactorului", "30"}, true},
		{"notes after the street", [4]string{"CONSTANŢA", "Mun. Constanţa", "Str. SPIRU HARET,PAVILION ADM,CAM.NR.1", "2A"},
			[4]string{"CONSTANŢA", "Mun. Constanţa", "Str. Spiru Haret", "2A"}, true},
		{"the number left out", [4]string{"NEAMŢ", "Orş. Târgu Neamţ", "Bld. Ştefan cel Mare", "119"}, [4]string{"NEAMŢ", "Orş. Târgu Neamţ", "B-dul STEFAN CEL MARE", ""}, true},
	}
	for _, tt := range tests {
		first := ParseANAF(tt.first[0], tt.first[1], tt.first[2], tt.first[3], "")
		second := ParseANAF(tt.second[0], tt.second[1], tt.second[2], tt.second[3], "")
		if got := SamePlace(first, second); got != tt.want {
			t.Errorf("%s: SamePlace = %v, want %v", tt.name, got, tt.want)
		}
		if got := SamePlace(second, first); got != tt.want {
			t.Errorf("%s, the other way round: SamePlace = %v, want %v", tt.name, got, tt.want)
		}
	}
}

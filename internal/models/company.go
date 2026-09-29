package models

import "time"

// Company represents a business entity stored in Supabase public.companies
type Company struct {
	CUI                int64      `json:"cui"`
	Denumire           string     `json:"denumire"`
	NrRegCom           string     `json:"nr_reg_com"`
	EUID               string     `json:"euid"`
	FormaJuridica      string     `json:"forma_juridica"`
	DataInmatriculare  *time.Time `json:"data_inmatriculare"`
	Stare              string     `json:"stare"`
	CaenCode           *string    `json:"caen_code"`
	AdresaCompleta     string     `json:"adresa_completa"`
	Judet              string     `json:"judet"`
	Localitate         string     `json:"localitate"`
	Strada             string     `json:"strada"`
	NumarStrada        string     `json:"numar_strada"`
	Bloc               string     `json:"bloc"`
	Scara              string     `json:"scara"`
	Etaj               string     `json:"etaj"`
	Apartament         string     `json:"apartament"`
	CodPostal          string     `json:"cod_postal"`
	Sector             *int16     `json:"sector"`
	Latitude           *float64   `json:"latitude"`
	Longitude          *float64   `json:"longitude"`
	HasFinancials      bool       `json:"has_financials"`
	CifraAfaceri       int64      `json:"cifra_afaceri"`
	VenituriTotale     int64      `json:"venituri_totale"`
	CheltuieliTotale   int64      `json:"cheltuieli_totale"`
	ProfitNet          int64      `json:"profit_net"`
	PierdereNeta       int64      `json:"pierdere_neta"`
	NumarSalariati     int32      `json:"numar_salariati"`
	ActiveImobilizate  int64      `json:"active_imobilizate"`
	ActiveCirculante   int64      `json:"active_circulante"`
	Stocuri            int64      `json:"stocuri"`
	Creante            int64      `json:"creante"`
	Datorii            int64      `json:"datorii"`
	Capitaluri         int64      `json:"capitaluri"`
	AnFinanciar        int16      `json:"an_financiar"`
}

// FinancialRecord holds parsed balance sheet data from ANAF
type FinancialRecord struct {
	CUI               int64
	CaenCode          string
	ActiveImobilizate int64 // I1
	ActiveCirculante  int64 // I2
	Stocuri           int64 // I3
	Creante           int64 // I4
	CasaBanci         int64 // I5
	CheltuieliAvans   int64 // I6
	Datorii           int64 // I7
	VenituriAvans     int64 // I8
	Provizioane       int64 // I9
	Capitaluri        int64 // I10
	CapitalVarsat     int64 // I11
	PatrimoniuRegiei  int64 // I12
	CifraAfaceri      int64 // I13
	VenituriTotale    int64 // I14
	CheltuieliTotale  int64 // I15
	ProfitBrut        int64 // I16
	PierdereBruta     int64 // I17
	ProfitNet         int64 // I18
	PierdereNeta      int64 // I19
	NumarSalariati    int32 // I20
}

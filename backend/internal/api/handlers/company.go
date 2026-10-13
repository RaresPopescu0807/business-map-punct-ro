package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

type CompanyHandler struct {
	pool *pgxpool.Pool
}

func NewCompanyHandler(pool *pgxpool.Pool) *CompanyHandler {
	return &CompanyHandler{pool: pool}
}

type CompanyDetailResponse struct {
	CUI               int64   `json:"cui"`
	Denumire          string  `json:"denumire"`
	FormaJuridica     string  `json:"forma_juridica"`
	NrRegCom          string  `json:"nr_reg_com"`
	DataInmatriculare string  `json:"data_inmatriculare"`
	CaenCode          string  `json:"caen_code"`
	CaenName          string  `json:"caen_name"`
	AdresaCompleta    string  `json:"adresa_completa"`
	Judet             string  `json:"judet"`
	Localitate        string  `json:"localitate"`
	HasFinancials     bool    `json:"has_financials"`
	CifraAfaceri      int64   `json:"cifra_afaceri"`
	ProfitNet         int64   `json:"profit_net"`
	PierdereNeta      int64   `json:"pierdere_neta"`
	NumarSalariati    int32   `json:"numar_salariati"`
	AnFinanciar       int16   `json:"an_financiar"`
	DistMeters        float64 `json:"dist_meters,omitempty"`
}

func (h *CompanyHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	cuiStr := r.URL.Query().Get("cui")
	if cuiStr == "" {
		http.Error(w, "missing cui parameter", http.StatusBadRequest)
		return
	}

	cui, err := strconv.ParseInt(cuiStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid cui parameter", http.StatusBadRequest)
		return
	}

	query := `
		SELECT 
			c.cui, 
			c.denumire, 
			c.forma_juridica, 
			COALESCE(c.nr_reg_com, ''), 
			COALESCE(c.data_inmatriculare::text, ''), 
			COALESCE(c.caen_code, ''), 
			COALESCE(cn.name_ro, ''), 
			COALESCE(c.adresa_completa, ''), 
			c.judet, 
			c.localitate, 
			c.has_financials, 
			c.cifra_afaceri, 
			GREATEST(c.rezultat_net, 0) AS profit_net, 
			GREATEST(-c.rezultat_net, 0) AS pierdere_neta, 
			c.numar_salariati, 
			c.an_financiar
		FROM public.companies c
		LEFT JOIN public.caen_codes cn ON c.caen_code = cn.code
		WHERE c.cui = $1
		LIMIT 1;
	`

	var resp CompanyDetailResponse
	err = h.pool.QueryRow(r.Context(), query, cui).Scan(
		&resp.CUI,
		&resp.Denumire,
		&resp.FormaJuridica,
		&resp.NrRegCom,
		&resp.DataInmatriculare,
		&resp.CaenCode,
		&resp.CaenName,
		&resp.AdresaCompleta,
		&resp.Judet,
		&resp.Localitate,
		&resp.HasFinancials,
		&resp.CifraAfaceri,
		&resp.ProfitNet,
		&resp.PierdereNeta,
		&resp.NumarSalariati,
		&resp.AnFinanciar,
	)
	if err != nil {
		http.Error(w, fmt.Sprintf("company not found: %v", err), http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

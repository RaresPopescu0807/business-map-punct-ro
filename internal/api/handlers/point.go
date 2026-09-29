package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PointHandler struct {
	pool *pgxpool.Pool
}

func NewPointHandler(pool *pgxpool.Pool) *PointHandler {
	return &PointHandler{pool: pool}
}

func (h *PointHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	latStr := q.Get("lat")
	lonStr := q.Get("lng")
	if lonStr == "" {
		lonStr = q.Get("lon")
	}

	lat, err1 := strconv.ParseFloat(latStr, 64)
	lon, err2 := strconv.ParseFloat(lonStr, 64)
	if err1 != nil || err2 != nil {
		http.Error(w, "missing or invalid lat/lng parameters", http.StatusBadRequest)
		return
	}

	radius := 30.0
	if rStr := q.Get("radius"); rStr != "" {
		if rVal, err := strconv.ParseFloat(rStr, 64); err == nil && rVal > 0 {
			radius = rVal
		}
	}

	query := `
		SELECT 
			cui, 
			denumire, 
			forma_juridica, 
			nr_reg_com, 
			data_inmatriculare::text, 
			COALESCE(caen_code, ''), 
			COALESCE(caen_name, ''), 
			adresa_completa, 
			judet, 
			localitate, 
			has_financials, 
			cifra_afaceri, 
			profit_net, 
			pierdere_neta, 
			numar_salariati, 
			an_financiar, 
			ROUND(dist_meters::numeric, 1)::float8
		FROM public.businesses_at_location($1, $2, $3);
	`

	rows, err := h.pool.Query(r.Context(), query, lat, lon, radius)
	if err != nil {
		http.Error(w, fmt.Sprintf("spatial query error: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type BusinessAtLocation struct {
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
		DistMeters        float64 `json:"dist_meters"`
	}

	results := make([]BusinessAtLocation, 0, 10)
	for rows.Next() {
		var b BusinessAtLocation
		if err := rows.Scan(
			&b.CUI, &b.Denumire, &b.FormaJuridica, &b.NrRegCom, &b.DataInmatriculare,
			&b.CaenCode, &b.CaenName, &b.AdresaCompleta, &b.Judet, &b.Localitate,
			&b.HasFinancials, &b.CifraAfaceri, &b.ProfitNet, &b.PierdereNeta,
			&b.NumarSalariati, &b.AnFinanciar, &b.DistMeters,
		); err == nil {
			results = append(results, b)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(results)
}

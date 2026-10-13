package handlers

import (
	"encoding/json"
	"fmt"
	"math"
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

func (h *PointHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	// If CUI is provided, find company by CUI
	if cuiStr := q.Get("cui"); cuiStr != "" {
		cui, err := strconv.ParseInt(cuiStr, 10, 64)
		if err == nil {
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
					c.an_financiar, 
					0.0
				FROM public.companies c
				LEFT JOIN public.caen_codes cn ON c.caen_code = cn.code
				WHERE c.cui = $1;
			`
			var b BusinessAtLocation
			err := h.pool.QueryRow(r.Context(), query, cui).Scan(
				&b.CUI, &b.Denumire, &b.FormaJuridica, &b.NrRegCom, &b.DataInmatriculare,
				&b.CaenCode, &b.CaenName, &b.AdresaCompleta, &b.Judet, &b.Localitate,
				&b.HasFinancials, &b.CifraAfaceri, &b.ProfitNet, &b.PierdereNeta,
				&b.NumarSalariati, &b.AnFinanciar, &b.DistMeters,
			)
			if err == nil {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode([]BusinessAtLocation{b})
				return
			}
		}
	}

	latStr := q.Get("lat")
	lonStr := q.Get("lng")
	if lonStr == "" {
		lonStr = q.Get("lon")
	}

	lat, err1 := strconv.ParseFloat(latStr, 64)
	lon, err2 := strconv.ParseFloat(lonStr, 64)
	if err1 != nil || err2 != nil {
		http.Error(w, "missing or invalid lat/lng or cui parameters", http.StatusBadRequest)
		return
	}

	radiusMeters := 50.0
	if rStr := q.Get("radius"); rStr != "" {
		if rVal, err := strconv.ParseFloat(rStr, 64); err == nil && rVal > 0 {
			radiusMeters = rVal
		}
	}

	// 1 degree latitude ~ 111,000 meters
	deltaLat := radiusMeters / 111000.0
	deltaLon := radiusMeters / 80000.0

	latMicro := int32(math.Round(lat * 1000000.0))
	lonMicro := int32(math.Round(lon * 1000000.0))
	deltaLatMicro := int32(math.Round(deltaLat * 1000000.0))
	deltaLonMicro := int32(math.Round(deltaLon * 1000000.0))

	minLat := latMicro - deltaLatMicro
	maxLat := latMicro + deltaLatMicro
	minLon := lonMicro - deltaLonMicro
	maxLon := lonMicro + deltaLonMicro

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
			c.an_financiar, 
			0.0
		FROM public.companies c
		LEFT JOIN public.caen_codes cn ON c.caen_code = cn.code
		WHERE c.latitude BETWEEN $1 AND $2
		  AND c.longitude BETWEEN $3 AND $4
		ORDER BY c.cifra_afaceri DESC
		LIMIT 50;
	`

	rows, err := h.pool.Query(r.Context(), query, minLat, maxLat, minLon, maxLon)
	if err != nil {
		http.Error(w, fmt.Sprintf("spatial query error: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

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

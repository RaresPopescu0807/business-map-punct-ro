package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type SearchHandler struct {
	pool *pgxpool.Pool
}

func NewSearchHandler(pool *pgxpool.Pool) *SearchHandler {
	return &SearchHandler{pool: pool}
}

func (h *SearchHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) < 2 {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
		return
	}

	limit := 15
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if lVal, err := strconv.Atoi(lStr); err == nil && lVal > 0 && lVal <= 50 {
			limit = lVal
		}
	}

	query := `
		SELECT 
			cui, 
			denumire, 
			forma_juridica, 
			judet, 
			localitate, 
			COALESCE(caen_code, ''), 
			cifra_afaceri, 
			numar_salariati, 
			ROUND(similarity::numeric, 2)::float4
		FROM public.search_companies($1, $2);
	`

	rows, err := h.pool.Query(r.Context(), query, q, limit)
	if err != nil {
		http.Error(w, fmt.Sprintf("search query error: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type SearchResult struct {
		CUI            int64   `json:"cui"`
		Denumire       string  `json:"denumire"`
		FormaJuridica  string  `json:"forma_juridica"`
		Judet          string  `json:"judet"`
		Localitate     string  `json:"localitate"`
		CaenCode       string  `json:"caen_code"`
		CifraAfaceri   int64   `json:"cifra_afaceri"`
		NumarSalariati int32   `json:"numar_salariati"`
		Similarity     float32 `json:"similarity"`
	}

	results := make([]SearchResult, 0, limit)
	for rows.Next() {
		var s SearchResult
		if err := rows.Scan(
			&s.CUI, &s.Denumire, &s.FormaJuridica, &s.Judet, &s.Localitate,
			&s.CaenCode, &s.CifraAfaceri, &s.NumarSalariati, &s.Similarity,
		); err == nil {
			results = append(results, s)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(results)
}

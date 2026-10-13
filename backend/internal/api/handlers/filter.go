package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type FilterHandler struct {
	pool *pgxpool.Pool
}

func NewFilterHandler(pool *pgxpool.Pool) *FilterHandler {
	return &FilterHandler{pool: pool}
}

var countyCodeToName = map[string]string{
	"AB": "Alba", "AR": "Arad", "AG": "Argeș", "BC": "Bacău", "BH": "Bihor",
	"BN": "Bistrița-Năsăud", "BT": "Botoșani", "BV": "Brașov", "BR": "Brăila",
	"BZ": "Buzău", "CS": "Caraș-Severin", "CL": "Călărași", "CJ": "Cluj",
	"CT": "Constanța", "CV": "Covasna", "DB": "Dâmbovița", "DJ": "Dolj",
	"GL": "Galați", "GR": "Giurgiu", "GJ": "Gorj", "HR": "Harghita",
	"HD": "Hunedoara", "IL": "Ialomița", "IS": "Iași", "IF": "Ilfov",
	"MM": "Maramureș", "MH": "Mehedinți", "MS": "Mureș", "NT": "Neamț",
	"OT": "Olt", "PH": "Prahova", "SM": "Satu Mare", "SJ": "Sălaj",
	"SB": "Sibiu", "SV": "Suceava", "TR": "Teleorman", "TM": "Timiș",
	"TL": "Tulcea", "VS": "Vaslui", "VL": "Vâlcea", "VN": "Vrancea",
	"B": "București",
}

func (h *FilterHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	var conditions []string
	var args []any
	argIdx := 1

	// Geographical filters
	if judet := strings.TrimSpace(q.Get("judet")); judet != "" && judet != "ALL" {
		if mapped, ok := countyCodeToName[strings.ToUpper(judet)]; ok {
			judet = mapped
		}
		conditions = append(conditions, fmt.Sprintf("(c.judet ILIKE $%d)", argIdx))
		args = append(args, judet)
		argIdx++
	}

	if localitate := strings.TrimSpace(q.Get("localitate")); localitate != "" {
		conditions = append(conditions, fmt.Sprintf("c.localitate = $%d", argIdx))
		args = append(args, localitate)
		argIdx++
	}

	if sectorStr := strings.TrimSpace(q.Get("sector")); sectorStr != "" {
		if s, err := strconv.Atoi(sectorStr); err == nil && s >= 1 && s <= 6 {
			conditions = append(conditions, fmt.Sprintf("c.sector = $%d", argIdx))
			args = append(args, s)
			argIdx++
		}
	}

	// CAEN filters
	if caenCode := strings.TrimSpace(q.Get("caen_code")); caenCode != "" {
		conditions = append(conditions, fmt.Sprintf("c.caen_code = $%d", argIdx))
		args = append(args, caenCode)
		argIdx++
	} else if caenDiv := strings.TrimSpace(q.Get("caen_division")); caenDiv != "" {
		conditions = append(conditions, fmt.Sprintf("LEFT(c.caen_code, 2) = $%d", argIdx))
		args = append(args, caenDiv)
		argIdx++
	} else if caenSec := strings.TrimSpace(q.Get("caen_section")); caenSec != "" {
		conditions = append(conditions, fmt.Sprintf("cn.section_code = $%d", argIdx))
		args = append(args, caenSec)
		argIdx++
	}

	// Legal form
	if formaJuridica := strings.TrimSpace(q.Get("forma_juridica")); formaJuridica != "" && formaJuridica != "ALL" {
		forms := strings.Split(formaJuridica, ",")
		if len(forms) == 1 {
			conditions = append(conditions, fmt.Sprintf("c.forma_juridica = $%d", argIdx))
			args = append(args, strings.TrimSpace(forms[0]))
			argIdx++
		} else {
			placeholders := make([]string, len(forms))
			for i, f := range forms {
				placeholders[i] = fmt.Sprintf("$%d", argIdx)
				args = append(args, strings.TrimSpace(f))
				argIdx++
			}
			conditions = append(conditions, fmt.Sprintf("c.forma_juridica IN (%s)", strings.Join(placeholders, ",")))
		}
	}

	// Financial filings filter
	if hasFin := q.Get("has_financials"); hasFin == "true" {
		conditions = append(conditions, "c.has_financials = TRUE")
	} else if hasFin == "false" {
		conditions = append(conditions, "c.has_financials = FALSE")
	}

	// Turnover range
	if minTurnoverStr := q.Get("min_turnover"); minTurnoverStr != "" {
		if val, err := strconv.ParseInt(minTurnoverStr, 10, 64); err == nil && val > 0 {
			conditions = append(conditions, fmt.Sprintf("c.cifra_afaceri >= $%d", argIdx))
			args = append(args, val)
			argIdx++
		}
	}
	if maxTurnoverStr := q.Get("max_turnover"); maxTurnoverStr != "" {
		if val, err := strconv.ParseInt(maxTurnoverStr, 10, 64); err == nil && val > 0 {
			conditions = append(conditions, fmt.Sprintf("c.cifra_afaceri <= $%d", argIdx))
			args = append(args, val)
			argIdx++
		}
	}

	// Employees range (numar salariati)
	if minEmpStr := q.Get("min_employees"); minEmpStr != "" {
		if val, err := strconv.Atoi(minEmpStr); err == nil && val > 0 {
			conditions = append(conditions, fmt.Sprintf("c.numar_salariati >= $%d", argIdx))
			args = append(args, val)
			argIdx++
		}
	}
	if maxEmpStr := q.Get("max_employees"); maxEmpStr != "" {
		if val, err := strconv.Atoi(maxEmpStr); err == nil && val >= 0 {
			conditions = append(conditions, fmt.Sprintf("c.numar_salariati <= $%d", argIdx))
			args = append(args, val)
			argIdx++
		}
	}

	// Profit vs Loss
	if q.Get("profit_only") == "true" {
		conditions = append(conditions, "c.rezultat_net > 0")
	}
	if q.Get("loss_only") == "true" {
		conditions = append(conditions, "c.rezultat_net < 0")
	}

	// Build query
	queryBuilder := strings.Builder{}
	queryBuilder.WriteString("SELECT c.cui FROM public.companies c ")
	if strings.Contains(strings.Join(conditions, " "), "cn.") {
		queryBuilder.WriteString("LEFT JOIN public.caen_codes cn ON c.caen_code = cn.code ")
	}

	if len(conditions) > 0 {
		queryBuilder.WriteString("WHERE ")
		queryBuilder.WriteString(strings.Join(conditions, " AND "))
	}

	queryBuilder.WriteString(" ORDER BY c.cifra_afaceri DESC LIMIT 200000")

	rows, err := h.pool.Query(r.Context(), queryBuilder.String(), args...)
	if err != nil {
		http.Error(w, fmt.Sprintf("filter query error: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	cuis := make([]int64, 0, 50000)
	for rows.Next() {
		var cui int64
		if err := rows.Scan(&cui); err == nil {
			cuis = append(cuis, cui)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Result-Count", fmt.Sprintf("%d", len(cuis)))
	_ = json.NewEncoder(w).Encode(cuis)
}

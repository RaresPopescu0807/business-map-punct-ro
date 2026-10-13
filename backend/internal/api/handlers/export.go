package handlers

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ExportHandler struct {
	pool *pgxpool.Pool
}

func NewExportHandler(pool *pgxpool.Pool) *ExportHandler {
	return &ExportHandler{pool: pool}
}

func (h *ExportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	var conditions []string
	var args []any
	argIdx := 1

	if judet := strings.TrimSpace(q.Get("judet")); judet != "" && judet != "ALL" {
		conditions = append(conditions, fmt.Sprintf("c.judet = $%d", argIdx))
		args = append(args, judet)
		argIdx++
	}
	if localitate := strings.TrimSpace(q.Get("localitate")); localitate != "" {
		conditions = append(conditions, fmt.Sprintf("c.localitate = $%d", argIdx))
		args = append(args, localitate)
		argIdx++
	}
	if caenCode := strings.TrimSpace(q.Get("caen_code")); caenCode != "" {
		conditions = append(conditions, fmt.Sprintf("c.caen_code = $%d", argIdx))
		args = append(args, caenCode)
		argIdx++
	} else if caenDiv := strings.TrimSpace(q.Get("caen_division")); caenDiv != "" {
		conditions = append(conditions, fmt.Sprintf("LEFT(c.caen_code, 2) = $%d", argIdx))
		args = append(args, caenDiv)
		argIdx++
	}
	if formaJuridica := strings.TrimSpace(q.Get("forma_juridica")); formaJuridica != "" && formaJuridica != "ALL" {
		conditions = append(conditions, fmt.Sprintf("c.forma_juridica = $%d", argIdx))
		args = append(args, formaJuridica)
		argIdx++
	}

	queryBuilder := strings.Builder{}
	queryBuilder.WriteString(`
		SELECT 
			c.cui, 
			c.denumire, 
			c.forma_juridica, 
			c.nr_reg_com, 
			c.judet, 
			c.localitate, 
			c.adresa_completa, 
			COALESCE(c.caen_code, ''), 
			COALESCE(cn.name_ro, ''), 
			c.cifra_afaceri, 
			GREATEST(c.rezultat_net, 0) AS profit_net, 
			GREATEST(-c.rezultat_net, 0) AS pierdere_neta, 
			c.numar_salariati
		FROM public.companies c
		LEFT JOIN public.caen_codes cn ON c.caen_code = cn.code
	`)

	if len(conditions) > 0 {
		queryBuilder.WriteString(" WHERE ")
		queryBuilder.WriteString(strings.Join(conditions, " AND "))
	}

	queryBuilder.WriteString(" ORDER BY c.cifra_afaceri DESC LIMIT 50000")

	rows, err := h.pool.Query(r.Context(), queryBuilder.String(), args...)
	if err != nil {
		http.Error(w, fmt.Sprintf("export query error: %v", err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=\"harta_afaceri_export.csv\"")

	csvWriter := csv.NewWriter(w)

	// UTF-8 BOM for Excel compatibility
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})

	// Header row
	_ = csvWriter.Write([]string{
		"CUI", "Denumire", "Forma Juridica", "Nr Reg Com",
		"Judet", "Localitate", "Adresa Completa",
		"Cod CAEN", "Denumire CAEN",
		"Cifra Afaceri (RON)", "Profit Net (RON)", "Pierdere Neta (RON)", "Numar Salariati",
	})

	flushCounter := 0
	for rows.Next() {
		var cui int64
		var denumire, forma, nrReg, judet, loc, adresa, caen, caenName string
		var turnover, profit, loss int64
		var employees int32

		if err := rows.Scan(
			&cui, &denumire, &forma, &nrReg, &judet, &loc, &adresa,
			&caen, &caenName, &turnover, &profit, &loss, &employees,
		); err != nil {
			continue
		}

		_ = csvWriter.Write([]string{
			strconv.FormatInt(cui, 10),
			denumire,
			forma,
			nrReg,
			judet,
			loc,
			adresa,
			caen,
			caenName,
			strconv.FormatInt(turnover, 10),
			strconv.FormatInt(profit, 10),
			strconv.FormatInt(loss, 10),
			strconv.Itoa(int(employees)),
		})

		flushCounter++
		if flushCounter%1000 == 0 {
			csvWriter.Flush()
		}
	}

	csvWriter.Flush()
}

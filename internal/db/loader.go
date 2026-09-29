package db

import (
	"context"
	"fmt"
	"time"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CompanyLoader struct {
	pool       *pgxpool.Pool
	batchSize  int
	batch      []*models.Company
	totalSaved int64
}

func NewCompanyLoader(ctx context.Context, dbURL string, batchSize int) (*CompanyLoader, error) {
	config, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		return nil, fmt.Errorf("parse db url: %w", err)
	}

	// Disable prepared statement cache for Supavisor transaction pooler compatibility
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	config.MaxConns = 10
	config.MinConns = 2
	config.MaxConnLifetime = 1 * time.Hour

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("connect to db: %w", err)
	}

	// Ping connection
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}

	if batchSize <= 0 {
		batchSize = 2500
	}

	return &CompanyLoader{
		pool:      pool,
		batchSize: batchSize,
		batch:     make([]*models.Company, 0, batchSize),
	}, nil
}

func (l *CompanyLoader) Close() {
	if l.pool != nil {
		l.pool.Close()
	}
}

// Add appends a company to the current batch, flushing when full
func (l *CompanyLoader) Add(ctx context.Context, comp *models.Company) error {
	l.batch = append(l.batch, comp)
	if len(l.batch) >= l.batchSize {
		return l.Flush(ctx)
	}
	return nil
}

// Flush writes the buffered companies using pgx.CopyFrom for maximum throughput
func (l *CompanyLoader) Flush(ctx context.Context) error {
	if len(l.batch) == 0 {
		return nil
	}

	columnNames := []string{
		"cui", "denumire", "nr_reg_com", "euid", "forma_juridica",
		"data_inmatriculare", "stare", "caen_code", "adresa_completa",
		"judet", "localitate", "strada", "numar_strada", "bloc",
		"scara", "etaj", "apartament", "cod_postal", "sector",
		"latitude", "longitude",
		"has_financials", "cifra_afaceri", "venituri_totale", "cheltuieli_totale",
		"profit_net", "pierdere_neta", "numar_salariati",
		"active_imobilizate", "active_circulante", "stocuri", "creante",
		"datorii", "capitaluri", "an_financiar",
	}

	source := pgx.CopyFromSlice(len(l.batch), func(i int) ([]any, error) {
		c := l.batch[i]
		return []any{
			c.CUI, c.Denumire, c.NrRegCom, c.EUID, c.FormaJuridica,
			c.DataInmatriculare, c.Stare, c.CaenCode, c.AdresaCompleta,
			c.Judet, c.Localitate, c.Strada, c.NumarStrada, c.Bloc,
			c.Scara, c.Etaj, c.Apartament, c.CodPostal, c.Sector,
			c.Latitude, c.Longitude,
			c.HasFinancials, c.CifraAfaceri, c.VenituriTotale, c.CheltuieliTotale,
			c.ProfitNet, c.PierdereNeta, c.NumarSalariati,
			c.ActiveImobilizate, c.ActiveCirculante, c.Stocuri, c.Creante,
			c.Datorii, c.Capitaluri, c.AnFinanciar,
		}, nil
	})

	conn, err := l.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire db connection: %w", err)
	}
	defer conn.Release()

	// Use temporary unlogged table or direct copy
	rowsCopied, err := conn.CopyFrom(
		ctx,
		pgx.Identifier{"public", "companies"},
		columnNames,
		source,
	)
	if err != nil {
		return fmt.Errorf("copy from failed: %w", err)
	}

	l.totalSaved += rowsCopied
	l.batch = l.batch[:0]
	return nil
}

func (l *CompanyLoader) TotalSaved() int64 {
	return l.totalSaved
}

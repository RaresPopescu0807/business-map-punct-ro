package db

import (
	"context"
	"fmt"
	"math"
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
	pool, err := NewPoolWithOptions(ctx, dbURL, PoolOptions{
		MaxConns:        10,
		MinConns:        2,
		MaxConnLifetime: 1 * time.Hour,
	})
	if err != nil {
		return nil, err
	}

	return NewCompanyLoaderWithPool(pool, batchSize), nil
}

// NewCompanyLoaderWithPool creates a CompanyLoader with an existing connection pool.
func NewCompanyLoaderWithPool(pool *pgxpool.Pool, batchSize int) *CompanyLoader {
	if batchSize <= 0 {
		batchSize = 2500
	}

	return &CompanyLoader{
		pool:      pool,
		batchSize: batchSize,
		batch:     make([]*models.Company, 0, batchSize),
	}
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
		"cifra_afaceri", "rezultat_net", "cui", "numar_salariati",
		"latitude", "longitude", "data_inmatriculare", "sector",
		"an_financiar", "has_financials", "denumire", "forma_juridica",
		"caen_code", "nr_reg_com", "judet", "localitate",
		"adresa_completa", "strada", "numar_strada", "bloc",
		"scara", "etaj", "apartament", "cod_postal",
	}

	maxRetries := 3
	var rowsCopied int64
	var lastErr error

	for attempt := 1; attempt <= maxRetries; attempt++ {
		source := pgx.CopyFromSlice(len(l.batch), func(i int) ([]any, error) {
			c := l.batch[i]
			rezNet := c.RezultatNet
			if rezNet == 0 {
				if c.PierdereNeta > 0 {
					rezNet = -c.PierdereNeta
				} else {
					rezNet = c.ProfitNet
				}
			}
			var latMicro, lonMicro int32
			if c.Latitude != nil {
				latMicro = int32(math.Round(*c.Latitude * 1000000.0))
			}
			if c.Longitude != nil {
				lonMicro = int32(math.Round(*c.Longitude * 1000000.0))
			}
			return []any{
				c.CifraAfaceri, rezNet, int32(c.CUI), c.NumarSalariati,
				latMicro, lonMicro, c.DataInmatriculare, c.Sector,
				c.AnFinanciar, c.HasFinancials, c.Denumire, c.FormaJuridica,
				c.CaenCode, c.NrRegCom, c.Judet, c.Localitate,
				c.AdresaCompleta, c.Strada, c.NumarStrada, c.Bloc,
				c.Scara, c.Etaj, c.Apartament, c.CodPostal,
			}, nil
		})


		conn, err := l.pool.Acquire(ctx)
		if err != nil {
			lastErr = fmt.Errorf("acquire db connection: %w", err)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		rowsCopied, lastErr = conn.CopyFrom(
			ctx,
			pgx.Identifier{"public", "companies"},
			columnNames,
			source,
		)
		conn.Release()

		if lastErr == nil {
			break
		}

		fmt.Printf("\n⚠️ Batch copy attempt %d/%d failed: %v. Retrying in %ds...\n", attempt, maxRetries, lastErr, attempt*2)
		time.Sleep(time.Duration(attempt*2) * time.Second)
	}

	if lastErr != nil {
		return fmt.Errorf("copy from failed after %d attempts: %w", maxRetries, lastErr)
	}

	l.totalSaved += rowsCopied
	l.batch = l.batch[:0]
	return nil
}

func (l *CompanyLoader) TotalSaved() int64 {
	return l.totalSaved
}

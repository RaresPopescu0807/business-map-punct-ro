package repository

import (
	"context"
	"reflect"
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/config"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/db"
)

// newTestRepository returns a repository on a temporary copy of the companies table: the real
// table is only read for its definition. The temporary table lives as long as the
// connection, so the repository has only one, closed when the test ends. It needs
// DATABASE_URL_COMPANIES and skips the test without it.
func newTestRepository(t *testing.T) *Repository {
	t.Helper()
	configuration := config.LoadConfig()
	if configuration.CompaniesDatabaseURL == "" {
		t.Skip("DATABASE_URL_COMPANIES not set")
	}
	ctx := context.Background()
	database, err := db.Open(ctx, configuration.CompaniesDatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	if _, err := database.ExecContext(ctx, `CREATE TEMP TABLE companies_test (LIKE public.companies INCLUDING ALL)`); err != nil {
		t.Fatal(err)
	}
	return &Repository{db: database, companiesDB: database, companiesTable: "pg_temp.companies_test"}
}

func TestCompaniesAgainstDatabase(t *testing.T) {
	ctx := context.Background()
	repo := newTestRepository(t)

	newTestCompany := func(cui int32, street string) Company {
		return Company{
			CUI: cui, Name: "FIRMA SRL", RegistrationCode: "J12/1/2020", RegisteredOn: "2024-07-08", LegalForm: "SRL",
			CAEN: "6201", County: "Cluj", Locality: "Municipiul Cluj-Napoca", Street: street, StreetNumber: "1", PostalCode: "400001",
			FullAddress: street + ", Nr. 1, Municipiul Cluj-Napoca, Jud. Cluj", FinancialYear: 2025,
			Turnover: 1000, NetResult: -5, Employees: 3,
		}
	}
	placedCompany := newTestCompany(1, "Str. A")
	placedCompany.Lat, placedCompany.Lon, placedCompany.GeocodePrecision = 46770000, 23590000, 1
	placedCompany.ANAFFlags = ANAFFound | ANAFVAT | ANAFPlacedAtFiscalDomicile
	placedCompany.ANAFCheckedOn, placedCompany.FiscalDomicile = "2026-11-12", "JUD. CLUJ, MUN. CLUJ-NAPOCA, STR. B, NR.2"
	unplacedCompany := newTestCompany(2, "Str. B")
	unplacedCompany.RegisteredOn, unplacedCompany.CAEN, unplacedCompany.Sector = "", "", 0 // stored as NULL
	if err := repo.RecreateCompanies(ctx, []Company{placedCompany, unplacedCompany}); err != nil {
		t.Fatal(err)
	}

	// The nullable columns are read back as the zero values they were stored from. The
	// address parts are not stored.
	var readBack []Company
	err := repo.companiesDB.SelectContext(ctx, &readBack, `
		SELECT cui, denumire, nr_reg_com, forma_juridica, judet, localitate, adresa_completa, an_financiar,
		       cifra_afaceri, rezultat_net, numar_salariati, latitude, longitude, geocode_precision,
		       COALESCE(data_inmatriculare::text, '') AS data_inmatriculare,
		       COALESCE(caen_code, '') AS caen_code, COALESCE(sector, 0) AS sector,
		       anaf_flags, COALESCE(anaf_verificat_la::text, '') AS anaf_verificat_la,
		       COALESCE(domiciliu_fiscal, '') AS domiciliu_fiscal
		FROM pg_temp.companies_test`)
	if err != nil {
		t.Fatal(err)
	}
	storedByCUI := map[int32]Company{}
	for _, company := range readBack {
		storedByCUI[company.CUI] = company
	}
	for _, want := range []Company{placedCompany, unplacedCompany} {
		want.Street, want.StreetNumber, want.PostalCode = "", "", ""
		if got := storedByCUI[want.CUI]; !reflect.DeepEqual(got, want) {
			t.Errorf("stored %+v\nwant   %+v", got, want)
		}
	}

	var nullCompanies int
	if err := repo.companiesDB.GetContext(ctx, &nullCompanies, `SELECT count(*) FROM pg_temp.companies_test
		WHERE data_inmatriculare IS NULL AND caen_code IS NULL AND sector IS NULL
		  AND anaf_flags = 0 AND anaf_verificat_la IS NULL AND domiciliu_fiscal IS NULL`); err != nil || nullCompanies != 1 {
		t.Errorf("%d companies stored with NULLs, want 1 (%v)", nullCompanies, err)
	}

	// A second import leaves only its own companies.
	if err := repo.RecreateCompanies(ctx, []Company{newTestCompany(3, "Str. C")}); err != nil {
		t.Fatal(err)
	}
	var companiesAfterReimport int
	if err := repo.companiesDB.GetContext(ctx, &companiesAfterReimport, `SELECT count(*) FROM pg_temp.companies_test`); err != nil || companiesAfterReimport != 1 {
		t.Fatalf("%d companies after the second import, %v", companiesAfterReimport, err)
	}
}

package repository

import (
	"context"
	"reflect"
	"testing"

	"github.com/RaresPopescu0807/business-map-punct-ro/internal/config"
	"github.com/RaresPopescu0807/business-map-punct-ro/internal/db"
)

// newTestRepository returns a repository on temporary copies of the companies and past years
// tables: the real tables are only read for their definitions. The temporary tables live as
// long as the connection, so the repository has only one, closed when the test ends. It needs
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
	if _, err := database.ExecContext(ctx, `CREATE TEMP TABLE companies_test (LIKE public.companies INCLUDING ALL);
		CREATE TEMP TABLE company_years_test (LIKE public.company_years INCLUDING ALL)`); err != nil {
		t.Fatal(err)
	}
	return &Repository{db: database, companiesDB: database, companiesTable: "pg_temp.companies_test", yearsTable: "pg_temp.company_years_test"}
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
	placedCompany.ANAFCheckedOn = "2026-11-12"
	unplacedCompany := newTestCompany(2, "Str. B")
	unplacedCompany.RegisteredOn, unplacedCompany.CAEN, unplacedCompany.Sector = "", "", 0 // stored as NULL
	unplacedCompany.FinancialYear = 2023
	// The years on the map: the latest statement's and the past years'.
	pastYears := []CompanyYear{{CUI: 1, Year: 2021}, {CUI: 2, Year: 2023}, {CUI: 2, Year: 2022}}
	placedCompany.MapYears, unplacedCompany.MapYears = 0b10001, 0b110
	if err := repo.RecreateCompanies(ctx, []Company{placedCompany, unplacedCompany}, pastYears); err != nil {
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
		       anaf_flags, COALESCE(anaf_verificat_la::text, '') AS anaf_verificat_la, ani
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
		  AND anaf_flags = 0 AND anaf_verificat_la IS NULL`); err != nil || nullCompanies != 1 {
		t.Errorf("%d companies stored with NULLs, want 1 (%v)", nullCompanies, err)
	}

	// A second import leaves only its own companies.
	if err := repo.RecreateCompanies(ctx, []Company{newTestCompany(3, "Str. C")}, nil); err != nil {
		t.Fatal(err)
	}
	var companiesAfterReimport int
	if err := repo.companiesDB.GetContext(ctx, &companiesAfterReimport, `SELECT count(*) FROM pg_temp.companies_test`); err != nil || companiesAfterReimport != 1 {
		t.Fatalf("%d companies after the second import, %v", companiesAfterReimport, err)
	}
}

func TestCompanyYearsAgainstDatabase(t *testing.T) {
	ctx := context.Background()
	repo := newTestRepository(t)

	// Only the years with another name or seat than today's are stored.
	pastYears := []CompanyYear{
		{CUI: 1, Year: 2022, FullAddress: "Str. A, Nr. 1, Municipiul Cluj-Napoca, Jud. Cluj"},
		{CUI: 1, Year: 2023},
		{CUI: 2, Year: 2022, Name: "VECHI SRL", FullAddress: "Str. B, Nr. 2, Oraş Floreşti, Jud. Cluj"},
		{CUI: 2, Year: 2023, Name: "VECHI SRL"},
	}
	if err := repo.RecreateCompanyYears(ctx, pastYears); err != nil {
		t.Fatal(err)
	}
	var stored []pastYearRow
	if err := repo.companiesDB.SelectContext(ctx, &stored, `SELECT cui, an, COALESCE(denumire, '') AS denumire,
		COALESCE(adresa_completa, '') AS adresa_completa FROM pg_temp.company_years_test ORDER BY cui, an`); err != nil {
		t.Fatal(err)
	}
	want := []pastYearRow{
		{1, 2022, "", pastYears[0].FullAddress},
		{2, 2022, "VECHI SRL", pastYears[2].FullAddress},
		{2, 2023, "VECHI SRL", ""},
	}
	if !reflect.DeepEqual(stored, want) {
		t.Errorf("stored %+v\nwant   %+v", stored, want)
	}
	var nulls int
	if err := repo.companiesDB.GetContext(ctx, &nulls, `SELECT count(*) FROM pg_temp.company_years_test
		WHERE (denumire IS NULL) <> (adresa_completa IS NULL)`); err != nil || nulls != 2 {
		t.Errorf("%d rows with a NULL, want 2 (%v)", nulls, err)
	}

	// A second import leaves only its own years.
	if err := repo.RecreateCompanyYears(ctx, pastYears[2:]); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := repo.companiesDB.GetContext(ctx, &count, `SELECT count(*) FROM pg_temp.company_years_test`); err != nil || count != 2 {
		t.Errorf("%d past years after the second import, want 2 (%v)", count, err)
	}
}

func TestSetMapYears(t *testing.T) {
	companies := []Company{{CUI: 1, FinancialYear: 2025}, {CUI: 2, FinancialYear: 2023}}
	if err := setMapYears(companies, []CompanyYear{{CUI: 1, Year: 2021}, {CUI: 2, Year: 2023}, {CUI: 2, Year: 2022}}); err != nil {
		t.Fatal(err)
	}
	if companies[0].MapYears != 0b10001 || companies[1].MapYears != 0b110 {
		t.Errorf("years %b and %b, want 10001 and 110", companies[0].MapYears, companies[1].MapYears)
	}
	if err := setMapYears([]Company{{CUI: 1, FinancialYear: 2020}}, nil); err == nil {
		t.Error("2020 has no bit, but no error")
	}
}

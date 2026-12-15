package config

import (
	"os"
	"path/filepath"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	// BACKEND: "supabase" (the default) or "neon", where the main database and the snapshot
	// are. The consumer project is its own Neon project, whatever the backend.
	Backend             string
	DatabaseURL         string
	ConsumerDatabaseURL string // DATABASE_URL_CONSUMER: the project that asks ANAF and keeps its answers

	// Supabase project the snapshot is uploaded to (Storage); without a secret key the
	// snapshot is only written to SnapshotPath.
	SupabaseURL       string
	SupabaseSecretKey string // SUPABASE_SECRET_KEY, or the legacy SUPABASE_SERVICE_ROLE_KEY

	// Neon's S3-compatible object storage, from neon/.env.
	S3Endpoint        string
	S3Region          string
	S3AccessKeyID     string
	S3SecretAccessKey string

	// Pipeline inputs.
	ONRCPath      string // ONRC register export, od_firme.csv
	ONRCDumpsDir  string // the register's yearly dumps, one directory per past year
	FinancialsDir string // ANAF financial statements, *AN<year>.txt
	OSMPath       string // OpenStreetMap extract of Romania, .osm.pbf
	OverturePath  string // Overture Maps places of Romania, from `make overture`
	FirstYear     int16  // FIRST_YEAR: the first year the map shows, 0 for only the latest

	// Pipeline outputs.
	SnapshotPath      string // map snapshot, also uploaded to storage
	GeocodeReportPath string // per-company geocoding report
}

// LoadConfig reads the configuration from the environment, after loading the nearest .env
// file (see resolvePath for where it is looked for), and neon/.env when BACKEND is neon.
// A variable already set is never replaced, so the root .env's DATABASE_URL stays Supabase's.
func LoadConfig() *Config {
	loadEnvFile(".env")
	backend := getEnvOrDefault("BACKEND", "supabase")
	databaseURL := os.Getenv("DATABASE_URL")
	if backend == "neon" {
		loadEnvFile("neon/.env")
		// The direct connection: the pipeline sets session settings, which Neon's pooler drops.
		databaseURL = os.Getenv("DATABASE_URL_UNPOOLED")
	}
	firstYear, err := strconv.Atoi(getEnvOrDefault("FIRST_YEAR", "2021"))
	if err != nil {
		panic("FIRST_YEAR: " + err.Error())
	}

	return &Config{
		Backend:             backend,
		DatabaseURL:         databaseURL,
		ConsumerDatabaseURL: os.Getenv("DATABASE_URL_CONSUMER"),
		SupabaseURL:         os.Getenv("SUPABASE_URL"),
		SupabaseSecretKey:   getEnvOrDefault("SUPABASE_SECRET_KEY", os.Getenv("SUPABASE_SERVICE_ROLE_KEY")),
		S3Endpoint:          os.Getenv("AWS_ENDPOINT_URL_S3"),
		S3Region:            os.Getenv("AWS_REGION"),
		S3AccessKeyID:       os.Getenv("AWS_ACCESS_KEY_ID"),
		S3SecretAccessKey:   os.Getenv("AWS_SECRET_ACCESS_KEY"),
		ONRCPath:            pathFromEnv("ONRC_PATH", "data/raw_data/11_2026/od_firme.csv"),
		ONRCDumpsDir:        pathFromEnv("ONRC_DUMPS_DIR", "data/raw_data/onrc"),
		FirstYear:           int16(firstYear),
		FinancialsDir:       pathFromEnv("FINANCIALS_DIR", "data/raw_data/financials"),
		OSMPath:             pathFromEnv("OSM_PATH", "data/romania-latest.osm.pbf"),
		OverturePath:        pathFromEnv("OVERTURE_PATH", "data/overture_places.csv"),
		SnapshotPath:        pathFromEnv("SNAPSHOT_PATH", "data/snapshot.json.gz"),
		GeocodeReportPath:   pathFromEnv("GEOCODE_REPORT_PATH", "data/geocode_report.csv"),
	}
}

// loadEnvFile loads the nearest envFile (a path such as "neon/.env"), if there is one.
func loadEnvFile(envFile string) {
	if envFileDirectory, ok := findUp(envFile); ok {
		_ = godotenv.Load(filepath.Join(envFileDirectory, envFile))
	}
}

func getEnvOrDefault(envName, defaultValue string) string {
	if envValue := os.Getenv(envName); envValue != "" {
		return envValue
	}
	return defaultValue
}

// pathFromEnv returns the resolved path in the environment variable envName, or defaultPath.
func pathFromEnv(envName, defaultPath string) string {
	return resolvePath(getEnvOrDefault(envName, defaultPath))
}

// resolvePath finds a repository-relative path when the binary runs from the repository
// root or from a directory below it (backend/, a package directory in tests). A path that
// does not exist yet, such as an output file, resolves next to the nearest existing
// parent directory.
func resolvePath(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	if pathDirectory, ok := findUp(path); ok {
		return filepath.Join(pathDirectory, path)
	}
	if parentDirectory, ok := findUp(filepath.Dir(path)); ok {
		return filepath.Join(parentDirectory, path)
	}
	return path
}

// findUp returns the nearest of the working directory and its first four ancestors
// ("." to "../../../..") in which path exists.
func findUp(path string) (string, bool) {
	for _, candidateDirectory := range []string{".", "..", "../..", "../../..", "../../../.."} {
		if _, err := os.Stat(filepath.Join(candidateDirectory, path)); err == nil {
			return candidateDirectory, true
		}
	}
	return "", false
}
